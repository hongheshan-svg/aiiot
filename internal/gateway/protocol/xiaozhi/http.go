package xiaozhi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	upgrade "github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

const (
	maxCheckInBody  = 64 << 10
	maxActivateBody = 4 << 10
)

// otaResponse is what the firmware reads (main/ota.cc). There must be an mqtt
// member only for a device that is to use MQTT, without websocket: even an empty
// one makes the device ignore that.
type otaResponse struct {
	ServerTime serverTime      `json:"server_time"`
	Firmware   firmware        `json:"firmware"`
	WebSocket  *socketSettings `json:"websocket,omitempty"`
	MQTT       *mqttSettings   `json:"mqtt,omitempty"`
	Activation *activationBody `json:"activation,omitempty"`
}

type serverTime struct {
	Timestamp      int64 `json:"timestamp"`       // UTC, milliseconds
	TimezoneOffset int   `json:"timezone_offset"` // minutes east of UTC
}

type firmware struct {
	Version string `json:"version"`
	URL     string `json:"url"` // empty: no upgrade
	// Force is 1 to install although the version is not newer.
	Force int `json:"force,omitempty"`
}

// socketSettings is persisted by the device. Token is always sent, because an
// empty one clears a token the device still holds.
type socketSettings struct {
	URL     string `json:"url"`
	Token   string `json:"token"`
	Version int    `json:"version"`
}

type activationBody struct {
	Code      string `json:"code,omitempty"`
	Message   string `json:"message,omitempty"`
	Challenge string `json:"challenge"`
}

// caller is an anonymous request that passed the rate limit and names a device
// and a product.
type caller struct {
	ctx      context.Context // bound to the tenant
	origin   origin
	mac      string
	clientID string
	target   target
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // the device is gone if this fails
}

func refuse(w http.ResponseWriter, status int, message string) {
	reply(w, status, map[string]string{"message": message})
}

func (a *adapter) fail(w http.ResponseWriter, what string, err error) {
	a.log.Error(what, "error", err)
	if errors.Is(err, kv.ErrUnavailable) { // what has to happen once waits for the store
		w.Header().Set("Retry-After", "5")
		refuse(w, http.StatusServiceUnavailable, "temporarily unavailable")
		return
	}
	refuse(w, http.StatusInternalServerError, "internal error")
}

func (a *adapter) admit(w http.ResponseWriter, r *http.Request) (caller, bool) {
	c := caller{ctx: r.Context(), origin: a.origin(r)}
	n, err := a.counts.Incr(c.ctx, "xiaozhi:requests:"+c.origin.source(), 1, time.Minute)
	if err != nil {
		a.fail(w, "could not count a request", err)
		return c, false
	}
	if n > int64(a.cfg.RequestsPerMinute) {
		w.Header().Set("Retry-After", "60")
		refuse(w, http.StatusTooManyRequests, "too many requests")
		return c, false
	}
	var macOK, clientOK bool
	c.mac, macOK = normalizeMAC(r.Header.Get("Device-Id"))
	c.clientID, clientOK = normalizeClientID(r.Header.Get("Client-Id"))
	if !macOK || !clientOK {
		refuse(w, http.StatusBadRequest, "Device-Id must be a MAC address and Client-Id a UUID")
		return c, false
	}
	c.ctx, c.target, err = a.resolve(c.ctx, chi.URLParam(r, "productKey"), c.origin.hostname())
	if errors.Is(err, errNoProduct) {
		refuse(w, http.StatusNotFound, "unknown product")
		return c, false
	}
	if err != nil {
		a.fail(w, "could not resolve the product", err)
		return c, false
	}
	return c, true
}

// readJSON reads a bounded body into v; an empty one leaves v as it is. raw, if
// set, takes the body as it was sent.
func readJSON(w http.ResponseWriter, r *http.Request, limit int64, v any, raw *[]byte) bool {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if _, big := errors.AsType[*http.MaxBytesError](err); big {
		refuse(w, http.StatusRequestEntityTooLarge, "body too large")
		return false
	}
	if raw != nil {
		*raw = b
	}
	if err != nil || (len(b) > 0 && json.Unmarshal(b, v) != nil) {
		refuse(w, http.StatusBadRequest, "malformed body")
		return false
	}
	return true
}

// challengeKey holds the challenge of a proof that has no activation code to go
// with it.
func challengeKey(id uuid.UUID, clientID string) string {
	return "xiaozhi:challenge:" + id.String() + ":" + clientID
}

func (a *adapter) challenge(ctx context.Context, id uuid.UUID, clientID string) (string, error) {
	challenge := uuid.NewString()
	return challenge, a.kv.Set(ctx, challengeKey(id, clientID), []byte(challenge), a.cfg.ActivationCodeTTL)
}

func (a *adapter) checkIn(w http.ResponseWriter, r *http.Request) {
	seen := exchange{at: time.Now(), header: r.Header}
	c, ok := a.admit(w, r)
	if !ok {
		return
	}
	var body struct {
		UUID        string `json:"uuid"`
		Application struct {
			Version string `json:"version"`
		} `json:"application"`
		Board struct {
			Type string `json:"type"`
		} `json:"board"`
		Protocol struct {
			Features struct {
				MCP *bool `json:"mcp"`
			} `json:"features"`
		} `json:"protocol"`
	}
	if !readJSON(w, r, maxCheckInBody, &body, &seen.body) {
		a.showUnreadable(c, tap.KindCheckIn, "check-in", seen, checkInBody)
		return
	}
	if body.UUID != "" && !strings.EqualFold(body.UUID, c.clientID) {
		refuse(w, http.StatusBadRequest, "uuid differs from Client-Id")
		return
	}
	// The User-Agent is "board/version".
	board, version, _ := strings.Cut(r.UserAgent(), "/")
	if body.Board.Type != "" {
		board = body.Board.Type
	}
	if body.Application.Version != "" {
		version = body.Application.Version
	}
	url, ok := a.socketURL(c.origin)
	if !ok {
		refuse(w, http.StatusBadRequest, "malformed Host")
		return
	}
	lang := core.ParseLanguage(r.Header.Get("Accept-Language"))
	report := device.Report{
		Key: c.mac, ClientID: c.clientID, FirmwareVersion: version, BoardType: board, Language: lang,
		IP: c.origin.address(), Source: c.origin.source(),
	}
	st, err := a.devices.CheckIn(c.ctx, c.target.product.ID, report)
	behindGateway := st.Device != nil && st.Device.ParentID != nil
	if err == nil && st.State == device.StateRegistered && !c.target.product.RequireProof && !behindGateway {
		// The operator has vouched for the device by entering it. Somebody else may
		// have been faster, or it has been disabled: the second look tells.
		if _, err = a.devices.Activate(c.ctx, st.Device.ID, c.clientID); err == nil || errors.Is(err, device.ErrDisabled) {
			st, err = a.devices.CheckIn(c.ctx, c.target.product.ID, report)
		}
	}
	if errors.Is(err, device.ErrRateLimited) {
		w.Header().Set("Retry-After", "3600")
		refuse(w, http.StatusTooManyRequests, "too many new devices")
		return
	}
	if err != nil {
		a.fail(w, "could not check a device in", err)
		return
	}
	if st.State == device.StateUnregistered || behindGateway {
		if st.Device != nil {
			seen.own = st.Device.ClientID
			a.show(c.target.product.TenantID, st.Device.ID, tap.KindCheckIn, "check-in", seen, checkInBody,
				http.StatusForbidden, map[string]string{"message": "the device is not registered"})
		}
		refuse(w, http.StatusForbidden, "the device is not registered")
		return
	}

	now := time.Now()
	res := otaResponse{
		ServerTime: serverTime{Timestamp: now.UnixMilli(), TimezoneOffset: offset(c.target.timezone, now)},
		// What the caller runs, never what is recorded: it may not be the device.
		Firmware:  firmware{Version: version},
		WebSocket: &socketSettings{URL: url, Version: a.cfg.ProtocolVersion},
	}
	switch st.State {
	case device.StateActive:
		res.Firmware = a.upgrade(c, st.Device.ID, version, board)
		ref := core.DeviceRef{
			TenantID: c.target.product.TenantID, ProductID: c.target.product.ID, DeviceID: st.Device.ID,
			DeviceKey: st.Device.DeviceKey, ClientID: c.clientID, Language: st.Device.Language,
			Epoch: core.Epoch(st.Device.CredentialEpoch),
		}
		mcp := body.Protocol.Features.MCP
		if res.MQTT, err = a.mqttFor(c, ref, mcp == nil || *mcp); err != nil {
			a.fail(w, "could not issue an MQTT credential", err)
			return
		}
		if res.MQTT != nil {
			res.WebSocket = nil
			break
		}
		res.WebSocket.Token, err = a.tokens.Issue(Name, ref, a.cfg.TokenTTL)
		if err != nil {
			a.fail(w, "could not issue a device token", err)
			return
		}
	case device.StatePending:
		message := a.activationMessage(c.ctx, c.target, lang)
		res.Activation = &activationBody{
			Code: st.Activation.Code, Challenge: st.Activation.Challenge,
			// The firmware only shows the message, and speaks the code.
			Message: message + "\n" + st.Activation.Code,
		}
	case device.StateForeign:
		// The firmware sends its proof to /activate only, and only for a
		// challenge. Without a code there is nothing to bind.
		if r.Header.Get("Activation-Version") == "2" && st.Device.SerialNumber != "" &&
			r.Header.Get("Serial-Number") == st.Device.SerialNumber {
			challenge, err := a.challenge(c.ctx, st.Device.ID, c.clientID)
			if err != nil {
				a.fail(w, "could not store a challenge", err)
				return
			}
			res.Activation = &activationBody{Challenge: challenge}
		}
		a.noteForeign(c.ctx, st)
	case device.StateUnproven, device.StateRegistered:
		// No code and no token before the proof. A device that cannot give one
		// gets no challenge either. An operator may have said which serial number
		// a registered device has.
		serial := r.Header.Get("Serial-Number")
		expected := st.State == device.StateUnproven || st.Device.SerialNumber == "" || st.Device.SerialNumber == serial
		if r.Header.Get("Activation-Version") == "2" && device.ValidSerial(serial) && expected {
			challenge, err := a.challenge(c.ctx, st.Device.ID, c.clientID)
			if err != nil {
				a.fail(w, "could not store a challenge", err)
				return
			}
			res.Activation = &activationBody{Challenge: challenge}
		} else {
			a.log.Info("check-in without a fitting serial number for a product that requires proof", "device", st.Device.ID.String())
		}
	case device.StateDisabled:
	}
	if st.Device != nil {
		seen.own = st.Device.ClientID
		a.show(c.target.product.TenantID, st.Device.ID, tap.KindCheckIn, "check-in", seen, checkInBody, http.StatusOK, res)
	}
	reply(w, http.StatusOK, res)
}

// upgrade is the firmware member for an active device: what it runs, or what it
// is to install. A failure is logged and keeps nobody from checking in.
func (a *adapter) upgrade(c caller, deviceID uuid.UUID, version, board string) firmware {
	out := firmware{Version: version}
	base, ok := a.downloadBase(c.origin)
	if !ok {
		base = "about:invalid" // nothing to be offered below
	}
	o, err := a.upgrades.CheckIn(c.ctx, deviceID, upgrade.Seen{Version: version, Board: board,
		Encrypted: c.origin.encrypted, Base: base})
	if err != nil {
		a.log.Error("could not look for an upgrade", "device", deviceID.String(), "error", err)
		return out
	}
	if o == nil {
		return out
	}
	out.Version, out.URL = o.Version, o.URL("")
	if o.Force {
		out.Force = 1
	}
	return out
}

// foreignBurst is how long one report of a foreign client stands for those that
// follow: a refused device checks in again and again.
const foreignBurst = 10 * time.Minute

// noteForeign counts and logs a check-in under another client id. No client id
// is logged.
func (a *adapter) noteForeign(ctx context.Context, st device.Status) {
	if st.Bound {
		a.foreign.Inc()
	}
	n, err := a.counts.Incr(ctx, "xiaozhi:foreign:"+st.Device.ID.String(), 1, foreignBurst)
	if err != nil {
		a.log.Warn("could not count a foreign check-in", "error", err)
		return
	}
	if n == 1 {
		a.log.Info("check-in with another client id", "device", st.Device.ID.String(), "bound", st.Bound)
	}
}

// offset is the offset of a time zone at t, in minutes east of UTC.
func offset(zone string, t time.Time) int {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return 0
	}
	_, seconds := t.In(loc).Zone()
	return seconds / 60
}

// proof is the body of an activation request of version 2; version 1 sends {}.
type proof struct {
	Algorithm    string `json:"algorithm"`
	SerialNumber string `json:"serial_number"`
	Challenge    string `json:"challenge"`
	HMAC         string `json:"hmac"`
}

func failureKey(source string) string { return "xiaozhi:activation-failures:" + source }

// activate answers 200 once the device is activated and 202 while it waits.
// For a product that requires proof it also answers 200 to the first proof of
// an inactive device: the firmware then checks in again at once, which is where
// it gets its code or, if an operator has registered it, its token.
// Refusals count against the source, which bounds guessing.
func (a *adapter) activate(w http.ResponseWriter, r *http.Request) {
	seen := exchange{at: time.Now(), header: r.Header}
	c, ok := a.admit(w, r)
	if !ok {
		return
	}
	failures := failureKey(c.origin.source())
	if n, err := a.counts.Value(c.ctx, failures); err != nil {
		a.fail(w, "could not read a counter", err)
		return
	} else if n >= int64(a.cfg.ActivationFailuresPer10m) {
		w.Header().Set("Retry-After", "600")
		refuse(w, http.StatusTooManyRequests, "too many failed activations")
		return
	}
	var p proof
	if !readJSON(w, r, maxActivateBody, &p, &seen.body) {
		a.showUnreadable(c, tap.KindActivation, "activate", seen, activateBody)
		return
	}
	status, err := a.activation(c, r.Header.Get("Serial-Number"), p)
	if err != nil {
		a.fail(w, "could not handle an activation", err)
		return
	}
	a.showActivation(c, seen, status)
	switch status {
	case http.StatusOK:
		refuse(w, status, "Device activated")
	case http.StatusAccepted:
		refuse(w, status, "Waiting for activation")
	default:
		if _, err := a.counts.Incr(c.ctx, failures, 1, 10*time.Minute); err != nil {
			a.fail(w, "could not count a failed activation", err)
			return
		}
		refuse(w, status, "activation refused")
	}
}

// activation decides one activation request and returns its status.
func (a *adapter) activation(c caller, serialHeader string, p proof) (int, error) {
	st, err := a.devices.Lookup(c.ctx, c.target.product.ID, c.mac, c.clientID)
	if errors.Is(err, device.ErrUnknownDevice) {
		return http.StatusNotFound, nil
	}
	if err != nil {
		return 0, err
	}
	if st.State == device.StateDisabled {
		return http.StatusForbidden, nil
	}
	if c.target.product.RequireProof && st.Device.Status == entdevice.StatusInactive &&
		(st.State == device.StateUnproven || st.State == device.StateForeign || st.State == device.StateRegistered) {
		return a.prove(c, st, serialHeader, p)
	}
	current := http.StatusAccepted
	if st.State == device.StateActive {
		current = http.StatusOK
	}
	// Firmware without a key sends no hmac, or an empty one.
	if p.HMAC == "" {
		if st.State == device.StateForeign {
			return http.StatusNotFound, nil
		}
		return current, nil
	}

	if st.State == device.StateRegistered {
		return current, nil // the next check-in activates it
	}

	valid, status, err := a.verify(c, serialHeader, p)
	if status != 0 || err != nil {
		return status, err
	}

	if st.State == device.StateForeign {
		if !valid || p.SerialNumber != st.Device.SerialNumber {
			return http.StatusForbidden, nil
		}
		// The challenge is good once.
		ok, err := a.kv.CompareAndDelete(c.ctx, challengeKey(st.Device.ID, c.clientID), []byte(p.Challenge))
		if err != nil || !ok {
			return http.StatusForbidden, err
		}
		if err := a.devices.Reclaim(c.ctx, st.Device.ID, p.SerialNumber, c.clientID); err != nil {
			return 0, fmt.Errorf("reclaim: %w", err)
		}
		a.log.Info("device took a new client id by proof of possession", "device", st.Device.ID.String())
		return http.StatusOK, nil
	}

	issued := st.Activation != nil && st.Activation.Challenge == p.Challenge
	switch {
	case !valid:
		if issued && st.State == device.StatePending {
			// A device with a wrong key must not be activated by its code.
			if err := a.devices.Withdraw(c.ctx, st.Device.ID, p.Challenge); err != nil {
				return 0, err
			}
		}
		a.log.Warn("wrong activation proof", "device", st.Device.ID.String())
		return http.StatusForbidden, nil
	case issued:
		return current, a.devices.SetSerial(c.ctx, st.Device.ID, c.clientID, p.SerialNumber)
	case st.State == device.StateActive:
		return current, nil
	}
	return http.StatusConflict, nil // the code has been replaced meanwhile
}

// verify checks the proof of a request. A status other than 0 refuses a request
// that is not a proof at all.
func (a *adapter) verify(c caller, serialHeader string, p proof) (valid bool, status int, err error) {
	if p.Algorithm != "hmac-sha256" || !device.ValidSerial(p.SerialNumber) ||
		(serialHeader != "" && serialHeader != p.SerialNumber) {
		return false, http.StatusBadRequest, nil
	}
	key, err := device.SerialKey(a.masterKey, c.target.product.Key, p.SerialNumber)
	if err != nil {
		return false, 0, err
	}
	return device.VerifyProof(key, p.Challenge, p.HMAC), 0, nil
}

// prove takes the proof that an inactive device owes before it gets a code. A
// registered device needs no code: the proof activates it.
func (a *adapter) prove(c caller, st device.Status, serialHeader string, p proof) (int, error) {
	if p.HMAC == "" {
		return http.StatusForbidden, nil
	}
	valid, status, err := a.verify(c, serialHeader, p)
	if status != 0 || err != nil {
		return status, err
	}
	registered := st.State == device.StateRegistered
	if registered && (st.Device.ParentID != nil || (st.Device.SerialNumber != "" && st.Device.SerialNumber != p.SerialNumber)) {
		valid = false
	}
	if !valid {
		a.log.Warn("wrong activation proof", "device", st.Device.ID.String())
		return http.StatusForbidden, nil
	}
	// The challenge is good once.
	ok, err := a.kv.CompareAndDelete(c.ctx, challengeKey(st.Device.ID, c.clientID), []byte(p.Challenge))
	if err != nil || !ok {
		return http.StatusForbidden, err
	}
	// Together, so that nobody else's proof comes between the two.
	err = a.store.WithTx(c.ctx, func(ctx context.Context, _ *ent.Client) error {
		if err := a.devices.Prove(ctx, st.Device.ID, c.clientID, p.SerialNumber); err != nil || !registered {
			return err
		}
		_, err := a.devices.Activate(ctx, st.Device.ID, c.clientID)
		return err
	})
	switch {
	case registered && errors.Is(err, device.ErrUnknownDevice):
		return http.StatusForbidden, nil // activated by another client, or disabled
	case err != nil:
		return 0, fmt.Errorf("prove: %w", err)
	}
	return http.StatusOK, nil
}
