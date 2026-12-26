package push

// Sending what one user is to get.

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/device"
	channel "github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushdelivery"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushmute"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushphone"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushqueue"
)

// timeToLive is how long a channel may keep a notification for a phone that is
// off.
const timeToLive = 12 * time.Hour

// errLost: another worker has the user now.
var errLost = errors.New("push: the lease was lost")

var ranks = map[string]int{"info": 0, "warning": 1, "critical": 2}

// item is a delivery with what it is about.
type item struct {
	row   *ent.PushDelivery
	alarm *ent.Alarm
	// group is the device that holds the alarm's, now: its gateway, or
	// itself. What one of them raised goes in one push.
	group uuid.UUID
}

// serving is one user being served.
type serving struct {
	s      *Service
	queue  uuid.UUID
	claim  uuid.UUID
	user   uuid.UUID
	phones []*ent.PushPhone
	pref   Preferences
	loc    *time.Location
}

// serve sends what is due for a user, if no other worker is at it.
func (s *Service) serve(ctx context.Context, queue, userID uuid.UUID) error {
	v := &serving{s: s, queue: queue, claim: store.NewID(), user: userID}
	now := s.clock()
	n, err := s.store.Client(ctx).PushQueue.Update().Where(pushqueue.ID(queue), pushqueue.DueAtLTE(now),
		pushqueue.Or(pushqueue.ClaimedUntilIsNil(), pushqueue.ClaimedUntilLT(now))).
		SetClaim(v.claim).SetClaimedUntil(now.Add(lease)).Save(ctx)
	if err != nil || n == 0 {
		return err
	}
	// On failure the lease runs out and another pass begins again.
	if err := v.run(ctx); err != nil {
		if errors.Is(err, errLost) {
			return nil
		}
		return err
	}
	return v.release(ctx)
}

func (v *serving) renew(ctx context.Context) error {
	n, err := v.s.store.Client(ctx).PushQueue.Update().Where(pushqueue.ID(v.queue), pushqueue.Claim(v.claim)).
		SetClaimedUntil(v.s.clock().Add(lease)).Save(ctx)
	if err == nil && n == 0 {
		err = errLost
	}
	return err
}

// release notes when to look again and gives up the lease.
func (v *serving) release(ctx context.Context) error {
	return v.s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		mine := func() *ent.PushQueueUpdate {
			return c.PushQueue.Update().Where(pushqueue.ID(v.queue), pushqueue.Claim(v.claim))
		}
		// Locking the row first, so that what is read next is all there is.
		if n, err := mine().SetUpdatedAt(time.Now()).Save(ctx); err != nil || n == 0 {
			return err
		}
		next, err := c.PushDelivery.Query().Where(pushdelivery.UserID(v.user),
			pushdelivery.StatusEQ(pushdelivery.StatusPending)).Order(pushdelivery.ByDueAt()).First(ctx)
		if err != nil && !ent.IsNotFound(err) {
			return err
		}
		u := mine().ClearClaim().ClearClaimedUntil()
		if next == nil {
			u.ClearDueAt()
		} else {
			u.SetDueAt(next.DueAt)
		}
		return u.Exec(ctx)
	})
}

func (v *serving) skip(ctx context.Context, ids []uuid.UUID, reason string) error {
	if len(ids) == 0 {
		return nil
	}
	return v.s.store.Client(ctx).PushDelivery.Update().Where(pushdelivery.IDIn(ids...)).
		SetStatus(pushdelivery.StatusSkipped).SetReason(reason).Exec(ctx)
}

// postpone moves a delivery to a later time.
func (v *serving) postpone(ctx context.Context, row *ent.PushDelivery, until time.Time, held pushdelivery.Held) error {
	return v.s.store.Client(ctx).PushDelivery.UpdateOneID(row.ID).SetDueAt(until).SetHeld(held).Exec(ctx)
}

func (v *serving) run(ctx context.Context) error {
	c, now := v.s.store.Client(ctx), v.s.clock()
	// Those that would be due within the merge window are taken along, so that
	// what comes at once goes in one push; a retry waits for its time.
	rows, err := c.PushDelivery.Query().Where(pushdelivery.UserID(v.user),
		pushdelivery.StatusEQ(pushdelivery.StatusPending), pushdelivery.Or(pushdelivery.DueAtLTE(now),
			pushdelivery.And(pushdelivery.Attempts(0), pushdelivery.HeldEQ(pushdelivery.HeldNone),
				pushdelivery.DueAtLTE(now.Add(v.s.cfg.MergeWindow))))).
		Order(pushdelivery.ByID()).Limit(batchLimit).All(ctx)
	if err != nil || len(rows) == 0 {
		return err
	}
	all := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		all[i] = r.ID
	}
	active, err := c.EndUser.Query().Where(enduser.ID(v.user), enduser.StatusEQ(enduser.StatusActive)).Exist(ctx)
	if err != nil {
		return err
	}
	if !active {
		return v.skip(ctx, all, "account")
	}
	if v.pref, err = v.s.Preferences(ctx, v.user); err != nil {
		return err
	}
	if !v.pref.Enabled {
		return v.skip(ctx, all, "disabled")
	}
	if err := v.loadPhones(ctx); err != nil {
		return err
	}
	if len(v.phones) == 0 {
		return v.skip(ctx, all, "no_phone")
	}
	items, err := v.wanted(ctx, rows)
	if err != nil {
		return err
	}
	for _, group := range grouped(items) {
		if err := v.send(ctx, group); err != nil {
			return err
		}
	}
	return nil
}

// loadPhones reads the phones that are still signed in, and the time zone of
// the quiet hours.
func (v *serving) loadPhones(ctx context.Context) error {
	c := v.s.store.Client(ctx)
	phones, err := c.PushPhone.Query().Where(pushphone.UserID(v.user)).
		Order(pushphone.ByLastSeenAt(), pushphone.ByID()).All(ctx)
	if err != nil {
		return err
	}
	sessions := make([]uuid.UUID, len(phones))
	for i, p := range phones {
		sessions[i] = p.SessionID
	}
	live, err := v.s.liveSessions(ctx, sessions)
	if err != nil {
		return err
	}
	v.phones = slices.DeleteFunc(phones, func(p *ent.PushPhone) bool { return !live[p.SessionID] })
	zone := v.pref.Timezone
	if zone == "" && len(v.phones) > 0 {
		zone = v.phones[len(v.phones)-1].Timezone
	}
	if v.loc, err = time.LoadLocation(zone); err != nil || zone == "" {
		v.loc = time.UTC
	}
	return nil
}

// wanted drops the deliveries that are not to be sent, postpones those that are
// not to be sent yet, and returns the rest.
func (v *serving) wanted(ctx context.Context, rows []*ent.PushDelivery) ([]item, error) {
	c, now := v.s.store.Client(ctx), v.s.clock()
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.AlarmID
	}
	found, err := c.Alarm.Query().Where(alarm.IDIn(ids...)).All(ctx)
	if err != nil {
		return nil, err
	}
	alarms := map[uuid.UUID]*ent.Alarm{}
	for _, a := range found {
		alarms[a.ID] = a
	}
	mutes, err := c.PushMute.Query().Where(pushmute.UserID(v.user)).All(ctx)
	if err != nil {
		return nil, err
	}
	muted := map[uuid.UUID]time.Time{}
	for _, m := range mutes {
		muted[m.DeviceID] = m.MutedAt
	}
	type has struct {
		since time.Time
		group uuid.UUID
		ok    bool
	}
	access := map[uuid.UUID]has{}
	quietStart, err1 := parseClock(v.pref.QuietStart)
	quietEnd, err2 := parseClock(v.pref.QuietEnd)
	if err := errors.Join(err1, err2); err != nil {
		return nil, err
	}
	var out []item
	drop := map[string][]uuid.UUID{}
	for _, r := range rows {
		a := alarms[r.AlarmID]
		if a == nil {
			drop["gone"] = append(drop["gone"], r.ID)
			continue
		}
		h, known := access[a.DeviceID]
		if !known {
			got, err := v.s.devices.Access(ctx, v.user, a.DeviceID)
			if err != nil && !errors.Is(err, device.ErrNotBound) {
				return nil, err
			}
			h = has{since: got.Since, ok: err == nil}
			if h.ok {
				h.group = got.Device.ID
				if got.Device.ParentID != nil {
					h.group = *got.Device.ParentID
				}
			}
			access[a.DeviceID] = h
		}
		severity := string(a.Severity)
		reason := ""
		switch {
		case !a.Active:
			reason = "cleared"
		case a.AcknowledgedAt != nil:
			reason = "acknowledged"
		case !h.ok || a.RaisedAt.Before(h.since):
			reason = "access"
		case ranks[severity] < ranks[v.pref.MinSeverity]:
			reason = "severity"
		case now.Sub(a.RaisedAt) > v.s.cfg.MaxAge:
			reason = "expired"
		}
		// A mute holds for the access during which it was set.
		if at, ok := muted[a.DeviceID]; ok && reason == "" && !at.Before(h.since) {
			reason = "muted"
		}
		// Sent to some of the phones already: only the others are left.
		if r.SentAt != nil && reason == "" {
			out = append(out, item{r, a, h.group})
			continue
		}
		if reason != "" {
			if r.SentAt != nil {
				if err := c.PushDelivery.UpdateOneID(r.ID).SetStatus(pushdelivery.StatusSent).Exec(ctx); err != nil {
					return nil, err
				}
				continue
			}
			drop[reason] = append(drop[reason], r.ID)
			continue
		}
		if severity != "critical" && v.pref.QuietEnabled {
			if until, quiet := quietUntil(now, v.loc, quietStart, quietEnd); quiet {
				if err := v.postpone(ctx, r, until, pushdelivery.HeldQuiet); err != nil {
					return nil, err
				}
				continue
			}
		}
		if r.Attempts == 0 && v.s.cfg.RepeatWindow > 0 {
			// The same condition, raised again, waits out the window.
			last, err := c.PushDelivery.Query().Where(pushdelivery.UserID(v.user), pushdelivery.RepeatKey(r.RepeatKey),
				pushdelivery.AlarmIDNEQ(r.AlarmID), pushdelivery.SentAtGT(now.Add(-v.s.cfg.RepeatWindow))).
				Order(pushdelivery.BySentAt()).All(ctx)
			if err != nil {
				return nil, err
			}
			if len(last) > 0 {
				until := last[len(last)-1].SentAt.Add(v.s.cfg.RepeatWindow)
				if err := v.postpone(ctx, r, until, r.Held); err != nil {
					return nil, err
				}
				continue
			}
		}
		out = append(out, item{r, a, h.group})
	}
	for reason, ids := range drop {
		if err := v.skip(ctx, ids, reason); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// grouped puts together what goes in one push: a retry as it was first sent,
// what waited through the quiet hours or for the cap, and else what one gateway
// raised at one stage. Those with a critical alarm come first.
func grouped(items []item) [][]item {
	byKey := map[string][]item{}
	var keys []string
	for _, it := range items {
		r := it.row
		var key string
		switch {
		case r.Batch != nil && r.Attempts > 0:
			key = "batch " + r.Batch.String()
		case r.Held != pushdelivery.HeldNone:
			key = string(r.Held)
		default:
			key = it.group.String() + " " + string(r.Stage)
		}
		if byKey[key] == nil {
			keys = append(keys, key)
		}
		byKey[key] = append(byKey[key], it)
	}
	out := make([][]item, len(keys))
	for i, k := range keys {
		g := byKey[k]
		// The most severe first, and of those the newest.
		slices.SortFunc(g, func(a, b item) int {
			if d := ranks[string(b.alarm.Severity)] - ranks[string(a.alarm.Severity)]; d != 0 {
				return d
			}
			return bytes.Compare(b.alarm.ID[:], a.alarm.ID[:])
		})
		out[i] = g
	}
	slices.SortStableFunc(out, func(a, b []item) int {
		return ranks[string(b[0].alarm.Severity)] - ranks[string(a[0].alarm.Severity)]
	})
	return out
}

// capped postpones a group that would exceed the pushes of an hour. A critical
// alarm is never held back.
func (v *serving) capped(ctx context.Context, group []item) (bool, error) {
	if group[0].row.Attempts > 0 || group[0].alarm.Severity == alarm.SeverityCritical {
		return false, nil
	}
	c, now := v.s.store.Client(ctx), v.s.clock()
	sent, err := c.PushDelivery.Query().Where(pushdelivery.UserID(v.user), pushdelivery.SentAtGT(now.Add(-time.Hour))).
		Order(pushdelivery.BySentAt()).All(ctx)
	if err != nil {
		return false, err
	}
	batches := map[uuid.UUID]bool{}
	for _, d := range sent {
		if d.Batch != nil {
			batches[*d.Batch] = true
		}
	}
	if len(batches) < v.s.cfg.HourlyCap {
		return false, nil
	}
	until := sent[0].SentAt.Add(time.Hour)
	for _, it := range group {
		if err := v.postpone(ctx, it.row, until, pushdelivery.HeldCap); err != nil {
			return false, err
		}
	}
	return true, nil
}

// name is what the push calls the device.
func (v *serving) name(ctx context.Context, id uuid.UUID) (string, error) {
	d, err := v.s.store.Client(ctx).Device.Query().Where(entdevice.ID(id)).WithProduct().Only(ctx)
	if err != nil {
		return "", err
	}
	if n := shortName(d.Name); n != "" {
		return n, nil
	}
	return shortName(d.Edges.Product.Name), nil
}

// send sends one push to the phones that have not had it and notes what became
// of it.
func (v *serving) send(ctx context.Context, group []item) error {
	if held, err := v.capped(ctx, group); err != nil || held {
		return err
	}
	top := group[0]
	repeat := top.row.Stage == pushdelivery.StageRepeat
	kind, held := KindAlarm, string(top.row.Held)
	switch {
	case top.row.Held != pushdelivery.HeldNone:
		kind = KindSummary
	case len(group) > 1:
		kind = KindGroup
	case repeat:
		kind = KindRepeat
	}
	data := map[string]string{"kind": kind}
	var name string
	if kind != KindSummary {
		subject := top.alarm.DeviceID
		if len(group) > 1 {
			subject = top.group
		}
		var err error
		if name, err = v.name(ctx, subject); err != nil {
			return err
		}
		data["alarm_id"], data["device_id"] = top.alarm.ID.String(), subject.String()
	}
	batch := store.NewID()
	if top.row.Batch != nil && top.row.Attempts > 0 {
		batch = *top.row.Batch
	}

	done := map[string]bool{}
	for _, it := range group {
		for _, p := range it.row.DonePhones {
			done[p] = true
		}
	}
	var delivered []string
	var retryAfter time.Duration
	retry, reason := false, ""
	for _, p := range v.phones {
		if done[p.ID.String()] {
			continue
		}
		if err := v.renew(ctx); err != nil {
			return err
		}
		title, body := wording(p.Locale, kind, string(top.alarm.Severity), held, repeat, name, len(group))
		result := channel.Result{Status: channel.NotConfigured}
		sender, err := v.s.senders(ctx, string(p.Channel))
		switch {
		case err != nil:
			v.s.log.Warn("cannot open the push channel", "channel", p.Channel, "error", err)
		case sender != nil:
			result = sender.Send(ctx, channel.Message{Token: p.Token, Title: title, Body: body, Data: data,
				CollapseID: batch.String(), TTL: timeToLive})
		}
		v.s.messages.WithLabelValues(string(p.Channel), result.Status.String()).Inc()
		switch result.Status {
		case channel.Sent:
			delivered = append(delivered, p.ID.String())
		case channel.InvalidToken:
			// Unless the phone has registered another token meanwhile.
			if _, err := v.s.store.Client(ctx).PushPhone.Delete().Where(pushphone.ID(p.ID),
				pushphone.TokenHash(p.TokenHash)).Exec(ctx); err != nil {
				return err
			}
			reason = "invalid_token"
		case channel.Retry:
			retry, retryAfter, reason = true, max(retryAfter, result.RetryAfter), "unavailable"
		case channel.NotConfigured:
			reason = "not_configured"
		default:
			reason = "refused"
			v.s.log.Warn("a push was refused", "channel", p.Channel, "reason", result.Reason, "detail", result.Detail)
		}
	}
	return v.record(ctx, group, batch, delivered, retry, retryAfter, reason)
}

func (v *serving) record(ctx context.Context, group []item, batch uuid.UUID, delivered []string,
	retry bool, retryAfter time.Duration, reason string) error {
	now := v.s.clock()
	return v.s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		for _, it := range group {
			r := it.row
			attempts := r.Attempts + 1
			done := append(slices.Clone(r.DonePhones), delivered...)
			u := c.PushDelivery.UpdateOneID(r.ID).SetAttempts(attempts).SetBatch(batch).SetDonePhones(done)
			if len(delivered) > 0 && r.SentAt == nil {
				u.SetSentAt(now)
			}
			switch {
			case retry && attempts < v.s.cfg.MaxAttempts:
				u.SetDueAt(now.Add(max(backoff(attempts), retryAfter))).SetReason(reason)
			case len(done) > 0:
				u.SetStatus(pushdelivery.StatusSent).SetReason("")
			default:
				u.SetStatus(pushdelivery.StatusFailed).SetReason(reason)
			}
			if err := u.Exec(ctx); err != nil && !ent.IsNotFound(err) {
				return err
			}
		}
		return nil
	})
}
