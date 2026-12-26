// Package enrolment keeps the voiceprints of family members: it enrols them
// from recordings, gives them to the conversation, calibrates them to the toy's
// microphone and removes them. It implements voiceprint.Service for the API and
// speaker.Members, Locks and Observer for the pipeline.
//
// Every method needs a context bound to the tenant.
package enrolment

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/familymember"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voicedevicesetting"
	entvoiceprint "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voiceprint"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/voiceprint"
)

// changedSubject is where every node hears that the family of an account has
// changed, so that running conversations stop using what was removed. A node
// that misses it reloads the family within the age limit of settings.
const changedSubject = "voiceprint.changed"

// Calibration from what the toy hears.
const (
	// calibrateScore and calibrateSpeech: only very sure, long, whole
	// utterances change a voiceprint.
	calibrateScore  = 0.60
	calibrateSpeech = 3 * time.Second
	// calibrateLead is by how much the utterance must be closer to the member
	// than to anybody else of the family.
	calibrateLead = 0.15
	// calibrateWeight is the most that what was heard counts against what was
	// enrolled, which counts 1: the original always dominates.
	calibrateWeight = 0.8
	// calibrateFull is the number of utterances at which it counts that much,
	// and the number the running mean looks back on.
	calibrateFull, calibrateMemory = 10, 20
)

// Service is safe for concurrent use. New makes one.
type Service struct {
	Store    *store.Store
	Embedder speaker.Embedder
	sealer   *crypto.Sealer
	bus      bus.Bus
	services *Services
	log      *slog.Logger

	mu       sync.Mutex
	revision map[uuid.UUID]uint64      // by account
	models   map[uuid.UUID]*heardModel // by tenant
}

// heardModel is what a tenant's speaker service last said its model is.
type heardModel struct {
	name  string
	asked time.Time
	busy  bool
}

// modelMaxAge is how long what the service said is taken as it is.
const modelMaxAge = 30 * time.Second

// New returns a Service. services says which tenants have a speaker service;
// embedder is what computes voiceprints, nil for services itself.
func New(s *store.Store, sealer *crypto.Sealer, b bus.Bus, services *Services, embedder speaker.Embedder,
	log *slog.Logger,
) *Service {
	if embedder == nil {
		embedder = services
	}
	return &Service{Store: s, Embedder: embedder, sealer: sealer, bus: b, services: services, log: log,
		revision: map[uuid.UUID]uint64{}, models: map[uuid.UUID]*heardModel{}}
}

// Listen keeps Revision up to date with what other nodes and the API change.
func (s *Service) Listen() (bus.Subscription, error) {
	return s.bus.Subscribe(changedSubject, func(m *bus.Msg) {
		var id uuid.UUID
		if json.Unmarshal(m.Data, &id) != nil {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.revision[id]++
	})
}

// Revision counts the changes of an account's family that this node has heard
// of.
func (s *Service) Revision(userID uuid.UUID) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.revision[userID]
}

// Changed tells every node that the family of the account has changed. Call it
// after the change is committed.
func (s *Service) Changed(ctx context.Context, userID uuid.UUID) {
	data, err := json.Marshal(userID)
	if err == nil {
		err = s.bus.Publish(ctx, changedSubject, data)
	}
	if err != nil && s.log != nil {
		s.log.Warn("could not announce a change of a family", "error", err)
	}
}

// Configured reports whether voiceprints can be made for the tenant.
func (s *Service) Configured(ctx context.Context) (bool, error) {
	if s.services == nil {
		return true, nil
	}
	return s.services.Configured(ctx)
}

// model names the model in use, or "" if that cannot be told now.
func (s *Service) model(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	m, err := s.Embedder.Model(ctx)
	if err != nil {
		if !errors.Is(err, ErrNotConfigured) && s.log != nil {
			s.log.Warn("the speaker service does not say its model", "error", err)
		}
		return ""
	}
	tenantID, _ := tenancy.Tenant(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.heard(tenantID).name = m.Name
	return m.Name
}

// heard returns the entry of a tenant. The caller holds mu.
func (s *Service) heard(tenantID uuid.UUID) *heardModel {
	h := s.models[tenantID]
	if h == nil {
		h = &heardModel{}
		s.models[tenantID] = h
	}
	return h
}

// knownModel is the model as far as it is known, without waiting for the
// service: it is asked in the background, for the next time.
func (s *Service) knownModel(ctx context.Context) string {
	tenantID, _ := tenancy.Tenant(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	h := s.heard(tenantID)
	if !h.busy && time.Since(h.asked) >= modelMaxAge {
		h.busy = true
		ctx := context.WithoutCancel(ctx)
		go func() {
			name := s.model(ctx)
			s.mu.Lock()
			defer s.mu.Unlock()
			h.busy = false
			// Without an answer it is asked again next time.
			if name != "" {
				h.asked = time.Now()
			}
		}()
	}
	return h.name
}

// on reports whether an app of the tenant has the feature. Users belong to the
// tenant, not to one of its apps, so it is off only when none has.
func (s *Service) on(ctx context.Context) (bool, error) {
	brands, err := s.Store.Client(ctx).Brand.Query().All(ctx)
	if err != nil {
		return false, fmt.Errorf("voiceprint: load brands: %w", err)
	}
	return slices.ContainsFunc(brands, func(b *ent.Brand) bool { return slices.Contains(b.Features, feature) }), nil
}

const feature = "voiceprint"

// sealed columns are bound to their row and purpose.
func data(tenantID, memberID uuid.UUID, column string) []byte {
	return []byte("voiceprint|" + tenantID.String() + "|" + memberID.String() + "|" + column)
}

func (s *Service) seal(ctx context.Context, memberID uuid.UUID, column string, v speaker.Vector) ([]byte, error) {
	if s.sealer == nil {
		return nil, errors.New("voiceprint: no master key")
	}
	tenantID, ok := tenancy.Tenant(ctx)
	if !ok {
		return nil, errors.New("voiceprint: the context is not bound to a tenant")
	}
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(x))
	}
	return s.sealer.Seal(b, data(tenantID, memberID, column))
}

func (s *Service) open(tenantID, memberID uuid.UUID, column string, sealed []byte) (speaker.Vector, error) {
	if s.sealer == nil {
		return nil, errors.New("voiceprint: no master key")
	}
	b, err := s.sealer.Open(sealed, data(tenantID, memberID, column))
	if err != nil || len(b)%4 != 0 || len(b) == 0 {
		return nil, errors.New("voiceprint: a stored voiceprint cannot be opened")
	}
	v := make(speaker.Vector, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return v, nil
}

// unit returns the sum of the vectors, each times its weight, at unit length.
func unit(weights []float64, vs ...speaker.Vector) speaker.Vector {
	sum := make([]float64, len(vs[0]))
	for k, v := range vs {
		var n float64
		for _, x := range v {
			n += float64(x) * float64(x)
		}
		if n = math.Sqrt(n); n == 0 || len(v) != len(sum) {
			continue
		}
		for i, x := range v {
			sum[i] += weights[k] * float64(x) / n
		}
	}
	var n float64
	for _, x := range sum {
		n += x * x
	}
	out := make(speaker.Vector, len(sum))
	if n = math.Sqrt(n); n > 0 {
		for i, x := range sum {
			out[i] = float32(x / n)
		}
	}
	return out
}

// ownedPrints are the voiceprints of the members of an account.
func ownedPrints(ctx context.Context, c *ent.Client, userID uuid.UUID) ([]*ent.Voiceprint, error) {
	return c.Voiceprint.Query().
		Where(entvoiceprint.HasMemberWith(familymember.OwnerUserID(userID))).WithMember().All(ctx)
}

// Enrol implements voiceprint.Service.
func (s *Service) Enrol(ctx context.Context, userID, memberID uuid.UUID, files [][]byte, consented time.Time) error {
	if len(files) != voiceprint.Recordings {
		return voiceprint.ErrUnsupported
	}
	recordings := make([][]int16, len(files))
	for i, f := range files {
		pcm, err := Recording(f)
		if err != nil {
			return err
		}
		recordings[i] = pcm
	}
	member, err := s.Store.Client(ctx).FamilyMember.Query().
		Where(familymember.ID(memberID), familymember.OwnerUserID(userID)).Only(ctx)
	if ent.IsNotFound(err) {
		return voiceprint.ErrNotFound
	} else if err != nil {
		return fmt.Errorf("voiceprint: %w", err)
	}
	m, err := s.Embedder.Model(ctx)
	if err != nil {
		return fmt.Errorf("%w: %v", voiceprint.ErrUnavailable, err)
	}
	vectors := make([]speaker.Vector, len(recordings))
	for i, pcm := range recordings {
		heard, err := throughToy(pcm)
		if err != nil {
			return fmt.Errorf("voiceprint: %w", err)
		}
		e, err := s.Embedder.Embed(ctx, speaker.Audio{PCM: heard, SampleRate: rate})
		if err == nil && e.Model.Name != m.Name {
			err = errors.New("the model changed")
		}
		if err != nil {
			return fmt.Errorf("%w: %v", voiceprint.ErrUnavailable, err)
		}
		vectors[i] = e.Vector
	}
	limits := m.Thresholds
	for i := range vectors {
		for j := range i {
			if speaker.Similarity(vectors[i], vectors[j]) < limits.Same {
				return voiceprint.ErrMismatch
			}
		}
	}
	weights := make([]float64, len(vectors))
	for i := range weights {
		weights[i] = 1
	}
	enrolled := unit(weights, vectors...)
	sealedEnrolled, err := s.seal(ctx, memberID, "enrolled", enrolled)
	if err != nil {
		return err
	}
	sealedVector, err := s.seal(ctx, memberID, "vector", enrolled)
	if err != nil {
		return err
	}
	tenantID, _ := tenancy.Tenant(ctx)
	err = s.Store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		// One enrolment of an account at a time, so that two voices that are too
		// similar cannot both get in.
		if err := iam.LockUser(ctx, c, userID); err != nil {
			return err
		}
		now, err := c.FamilyMember.Query().Where(familymember.ID(memberID), familymember.OwnerUserID(userID)).Only(ctx)
		// Consent was given for the member as they were, and a deletion since
		// this enrolment began stands.
		if ent.IsNotFound(err) || err == nil && now.Role != member.Role {
			return voiceprint.ErrNotFound
		} else if err != nil {
			return err
		}
		// The member is there: trying again is all it takes.
		if now.VoiceRevision != member.VoiceRevision {
			return fmt.Errorf("%w: a deletion overtook the enrolment", voiceprint.ErrUnavailable)
		}
		prints, err := ownedPrints(ctx, c, userID)
		if err != nil {
			return err
		}
		for _, p := range prints {
			if p.MemberID == memberID || p.Model != m.Name {
				continue
			}
			for column, b := range map[string][]byte{"enrolled": p.Enrolled, "vector": p.Vector} {
				other, err := s.open(tenantID, p.MemberID, column, b)
				if err != nil {
					continue // unusable, so nothing to be confused with
				}
				if speaker.Similarity(enrolled, other) >= limits.Similar {
					return voiceprint.ErrTooSimilar
				}
			}
		}
		if _, err := c.Voiceprint.Delete().Where(entvoiceprint.MemberID(memberID)).Exec(ctx); err != nil {
			return err
		}
		return c.Voiceprint.Create().SetMemberID(memberID).SetModel(m.Name).SetEnrolled(sealedEnrolled).
			SetVector(sealedVector).SetConsentedAt(consented.UTC().Truncate(time.Microsecond)).Exec(ctx)
	})
	if err != nil {
		return fmt.Errorf("voiceprint: enrol: %w", err)
	}
	s.Changed(ctx, userID)
	return nil
}

// Delete removes a member's voiceprint, if there is one.
func (s *Service) Delete(ctx context.Context, userID, memberID uuid.UUID) error {
	err := s.Store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		if err := iam.LockUser(ctx, c, userID); err != nil {
			return err
		}
		ok, err := c.FamilyMember.Query().Where(familymember.ID(memberID), familymember.OwnerUserID(userID)).Exist(ctx)
		if err != nil {
			return err
		}
		if !ok {
			return voiceprint.ErrNotFound
		}
		if _, err := c.Voiceprint.Delete().Where(entvoiceprint.MemberID(memberID)).Exec(ctx); err != nil {
			return err
		}
		if err := voiceprint.Forget(ctx, c, memberID); err != nil {
			return err
		}
		return voiceprint.Unlock(ctx, c, userID, "")
	})
	if err != nil {
		return fmt.Errorf("voiceprint: delete: %w", err)
	}
	s.Changed(ctx, userID)
	return nil
}

// Statuses says for each member of the account that has a voiceprint what may
// be told about it; the others have none.
func (s *Service) Statuses(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]voiceprint.Status, error) {
	prints, err := ownedPrints(ctx, s.Store.Client(ctx), userID)
	if err != nil {
		return nil, fmt.Errorf("voiceprint: %w", err)
	}
	out := map[uuid.UUID]voiceprint.Status{}
	if len(prints) == 0 {
		return out, nil
	}
	model := s.model(ctx)
	for _, p := range prints {
		at := p.ConsentedAt.UTC()
		st := voiceprint.Status{State: voiceprint.Enrolled, ConsentedAt: &at}
		// While the service cannot be asked, nothing is said to have changed.
		if model != "" && p.Model != model {
			st.State = voiceprint.NeedsEnrolment
		}
		out[p.MemberID] = st
	}
	return out, nil
}

// Usable reports whether the account has a voiceprint that can be compared. If
// all of them are of another model, the locks of its devices are turned off.
func (s *Service) Usable(ctx context.Context, userID uuid.UUID) (bool, error) {
	statuses, err := s.Statuses(ctx, userID)
	if err != nil {
		return false, err
	}
	for _, st := range statuses {
		if st.State == voiceprint.Enrolled {
			return true, nil
		}
	}
	if len(statuses) > 0 {
		// Asked outside: nothing waits for a service inside the transaction.
		model := s.model(ctx)
		err = s.Store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
			if err := iam.LockUser(ctx, c, userID); err != nil {
				return err
			}
			return voiceprint.Unlock(ctx, c, userID, model)
		})
	}
	return false, err
}

// VoiceLocks implements voiceprint.Service.
func (s *Service) VoiceLocks(ctx context.Context, deviceIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := s.Store.Client(ctx).VoiceDeviceSetting.Query().
		Where(voicedevicesetting.DeviceIDIn(deviceIDs...), voicedevicesetting.VoiceLockNEQ(voicedevicesetting.VoiceLockOff)).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("enrolment: locks: %w", err)
	}
	out := make(map[uuid.UUID]string, len(rows))
	for _, r := range rows {
		out[r.DeviceID] = string(r.VoiceLock)
	}
	return out, nil
}

// SetLock sets the voice lock of a device that the account owns. A lock needs
// an enrolled voiceprint: ask Usable first, which may call the speaker service
// and so does not belong in a transaction, and call Changed afterwards.
func (s *Service) SetLock(ctx context.Context, userID, deviceID uuid.UUID, lock string) error {
	err := s.Store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		// Against the deletion of the last voiceprint at the same time.
		if err := iam.LockUser(ctx, c, userID); err != nil {
			return err
		}
		if lock != voiceprint.LockOff {
			left, err := c.Voiceprint.Query().Where(entvoiceprint.HasMemberWith(familymember.OwnerUserID(userID))).Exist(ctx)
			if err != nil {
				return err
			}
			if !left {
				return voiceprint.ErrNeedsEnrol
			}
		}
		set := voicedevicesetting.VoiceLock(lock)
		n, err := c.VoiceDeviceSetting.Update().Where(voicedevicesetting.DeviceID(deviceID)).SetVoiceLock(set).Save(ctx)
		if err != nil || n > 0 || lock == voiceprint.LockOff {
			return err
		}
		return c.VoiceDeviceSetting.Create().SetDeviceID(deviceID).SetVoiceLock(set).Exec(ctx)
	})
	if err != nil {
		return fmt.Errorf("voiceprint: set the lock: %w", err)
	}
	return nil
}

func (s *Service) owner(ctx context.Context, deviceID uuid.UUID) (uuid.UUID, error) {
	b, err := s.Store.Client(ctx).DeviceBinding.Query().
		Where(devicebinding.DeviceID(deviceID), devicebinding.RoleEQ(devicebinding.RoleOwner)).Only(ctx)
	if ent.IsNotFound(err) {
		return uuid.Nil, nil
	}
	if err != nil {
		return uuid.Nil, err
	}
	return b.UserID, nil
}

// Members implements speaker.Members: the enrolled members of the family that
// owns the device. There are none without a speaker service.
func (s *Service) Members(ctx context.Context, d core.DeviceRef) ([]speaker.Member, error) {
	if on, err := s.on(ctx); err != nil || !on {
		return nil, err
	}
	userID, err := s.owner(ctx, d.DeviceID)
	if err != nil || userID == uuid.Nil {
		return nil, err
	}
	prints, err := ownedPrints(ctx, s.Store.Client(ctx), userID)
	if err != nil {
		return nil, fmt.Errorf("voiceprint: %w", err)
	}
	if len(prints) == 0 {
		return nil, nil
	}
	if ok, err := s.Configured(ctx); err != nil || !ok {
		return nil, err
	}
	model := s.knownModel(ctx)
	tenantID, _ := tenancy.Tenant(ctx)
	var out []speaker.Member
	for _, p := range prints {
		if model != "" && p.Model != model {
			continue
		}
		v, err := s.open(tenantID, p.MemberID, "vector", p.Vector)
		if err != nil {
			if s.log != nil {
				s.log.Error("a stored voiceprint cannot be opened; it has to be enrolled again", "member", p.MemberID)
			}
			continue
		}
		m := p.Edges.Member
		out = append(out, speaker.Member{ID: m.ID, Name: m.Name, Role: speaker.Role(m.Role), Model: p.Model, Vector: v,
			Revision: m.VoiceRevision})
	}
	return out, nil
}

// Lock implements speaker.Locks.
func (s *Service) Lock(ctx context.Context, d core.DeviceRef) (speaker.Lock, error) {
	if on, err := s.on(ctx); err != nil || !on {
		return speaker.LockOff, err
	}
	locks, err := s.VoiceLocks(ctx, []uuid.UUID{d.DeviceID})
	if err != nil {
		return speaker.LockOff, err
	}
	if l, ok := locks[d.DeviceID]; ok {
		return speaker.Lock(l), nil
	}
	return speaker.LockOff, nil
}

// Observe implements speaker.Observer: it calibrates the voiceprint of an adult
// to what the toy hears. Children are left as they enrolled: their voices are
// harder to tell apart, and what calibration does to them has not been measured.
func (s *Service) Observe(ctx context.Context, o speaker.Observation) {
	if !o.Whole || o.Speech < calibrateSpeech || o.Score < calibrateScore || len(o.Vector) == 0 {
		return
	}
	if err := s.calibrate(ctx, o); err != nil && s.log != nil {
		s.log.Warn("could not calibrate a voiceprint", "error", err)
	}
}

func (s *Service) calibrate(ctx context.Context, o speaker.Observation) error {
	userID, err := s.owner(ctx, o.Device.DeviceID)
	if err != nil || userID == uuid.Nil {
		return err
	}
	tenantID, _ := tenancy.Tenant(ctx)
	return s.Store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		if err := iam.LockUser(ctx, c, userID); err != nil {
			return err
		}
		prints, err := ownedPrints(ctx, c, userID)
		if err != nil {
			return err
		}
		var own *ent.Voiceprint
		var others []speaker.Vector
		for _, p := range prints {
			if p.MemberID == o.MemberID {
				own = p
				continue
			}
			if p.Model != o.Model {
				continue
			}
			v, err := s.open(tenantID, p.MemberID, "vector", p.Vector)
			if err != nil {
				return err
			}
			others = append(others, v)
		}
		if own == nil || own.Model != o.Model || own.Edges.Member.Role != familymember.RoleAdult {
			return nil
		}
		enrolled, err := s.open(tenantID, o.MemberID, "enrolled", own.Enrolled)
		if err != nil {
			return err
		}
		current, err := s.open(tenantID, o.MemberID, "vector", own.Vector)
		if err != nil {
			return err
		}
		for _, other := range others {
			if speaker.Similarity(o.Vector, other) > speaker.Similarity(o.Vector, current)-calibrateLead {
				return nil // never towards another member
			}
		}
		observed := unit([]float64{1}, o.Vector)
		if len(own.Observed) > 0 {
			before, err := s.open(tenantID, o.MemberID, "observed", own.Observed)
			if err != nil {
				return err
			}
			n := float64(min(own.SampleCount, calibrateMemory-1))
			observed = unit([]float64{n / (n + 1), 1 / (n + 1)}, before, o.Vector)
		}
		weight := calibrateWeight * float64(min(own.SampleCount+1, calibrateFull)) / calibrateFull
		next := unit([]float64{1, weight}, enrolled, observed)
		for _, other := range others {
			if speaker.Similarity(next, other) > speaker.Similarity(enrolled, other)+0.05 {
				return nil
			}
		}
		sealedNext, err := s.seal(ctx, o.MemberID, "vector", next)
		if err != nil {
			return err
		}
		sealedObserved, err := s.seal(ctx, o.MemberID, "observed", observed)
		if err != nil {
			return err
		}
		return c.Voiceprint.UpdateOneID(own.ID).SetVector(sealedNext).SetObserved(sealedObserved).
			AddSampleCount(1).Exec(ctx)
	})
}

var _ voiceprint.Service = (*Service)(nil)
