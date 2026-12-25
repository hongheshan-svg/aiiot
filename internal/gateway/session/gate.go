package session

// The gate for control over connections that are not encrypted. It is an allow
// list: whatever it does not know to be harmless is control.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
)

// permit is the gate: every message for the connected device or one behind it
// that the runtime hands to the adapter or to a capability passes it, in Send
// or in ask. Over a link that is not encrypted it returns
// core.ErrLinkNotEncrypted for control, unless the product of the connected
// device allows such control. The link is the connected device's, so its
// product decides also for the devices behind it. The product is read now and
// not taken from the snapshot of the session, so that a switch counts at once,
// also for a connection that lasts for weeks.
func (s *session) permit(ctx context.Context, m core.Message) error {
	if s.conn.Encrypted() || !isControl(m, s.protocol()) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
	defer cancel()
	allowed, err := s.r.store.Client(ctx).Product.Query().
		Where(product.ID(s.peer.Product.ID), product.AllowPlaintextControl(true)).Exist(ctx)
	if err != nil {
		return fmt.Errorf("session: read whether the product allows control over this link: %w", err)
	}
	if allowed {
		return nil
	}
	s.r.metrics.controlRefused.WithLabelValues(s.adapter.Name(), string(s.conn.Kind())).Inc()
	if s.refusalLogged.CompareAndSwap(false, true) {
		args := []any{"code", core.CodeLinkNotEncrypted, "message_type", m.MessageType()}
		if s.conn.ForwardedProtoIgnored() {
			args = append(args, "hint", "the handshake carried X-Forwarded-Proto, which was ignored because the peer "+
				"is not a trusted proxy; if it is your reverse proxy, list it in xiaozhi.trusted_proxies")
		}
		s.log.Warn("refused to control the device over an unencrypted link; further refusals are not logged", args...)
	}
	return core.ErrLinkNotEncrypted
}

// isControl reports whether m, on its way to a device, may change what the
// device does.
//
// This is the one list of what is not control. A new message type is refused on
// a plain link until someone adds it here on purpose. The handshake and the
// farewell of a connection are the adapter's own and have no core message.
func isControl(m core.Message, p protocol.Session) bool {
	switch m := m.(type) {
	// What a conversation and its media need.
	case core.MediaFrame, core.MediaOpen, core.MediaClose, core.MediaAbort,
		core.WakeWord, core.Transcript, core.Emotion:
		return false
	// Who is there.
	case core.Presence:
		return false
	// The answer to a request that the device itself made.
	case core.ServiceReply:
		return false
	case core.MCP:
		return mcpIsControl(m.Payload)
	case core.Native:
		// Only the adapter knows its own vocabulary.
		n, ok := p.(protocol.NativeClassifier)
		return !ok || !n.HarmlessNative(m)
	default:
		return true
	}
}

// mcpIsControl reports whether an MCP message is anything but discovery,
// housekeeping or a response to a request of the device. The device reads the
// same bytes with a parser of its own, so whatever two parsers could read
// differently is control: a member that JSON-RPC does not have (member names
// may be matched without regard to case), one that is there twice, or anything
// after the object.
func mcpIsControl(payload json.RawMessage) bool {
	members, err := jsonrpcMembers(payload)
	if err != nil {
		return true
	}
	method, request := members["method"]
	if !request {
		_, result := members["result"]
		_, failure := members["error"]
		return members["id"] == nil || result == failure
	}
	var name string
	if json.Unmarshal(method, &name) != nil {
		return true
	}
	switch name {
	case "initialize", "notifications/initialized", "tools/list", "ping":
		return false
	}
	return true
}

var errNotJSONRPC = errors.New("session: not one JSON-RPC message")

// jsonrpcMembers reads the members of a single JSON-RPC message.
func jsonrpcMembers(payload []byte) (map[string]json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(payload))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, errNotJSONRPC
	}
	members := map[string]json.RawMessage{}
	for d.More() {
		t, err := d.Token()
		name, ok := t.(string)
		if err != nil || !ok {
			return nil, errNotJSONRPC
		}
		switch name {
		case "jsonrpc", "id", "method", "params", "result", "error":
		default:
			return nil, errNotJSONRPC
		}
		if _, twice := members[name]; twice {
			return nil, errNotJSONRPC
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return nil, errNotJSONRPC
		}
		members[name] = value
	}
	if _, err := d.Token(); err != nil {
		return nil, errNotJSONRPC
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, errNotJSONRPC
	}
	return members, nil
}
