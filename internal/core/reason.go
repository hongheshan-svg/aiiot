package core

// CloseReason says why a session ended. The values are stable: they are metric
// labels, appear in logs and reach devices where the protocol can carry them.
type CloseReason string

// The close reasons.
const (
	// ReasonDeviceClosed: the device ended the connection in an orderly way.
	ReasonDeviceClosed CloseReason = "device_closed"
	// ReasonConnectionLost: the connection broke or stopped answering.
	ReasonConnectionLost CloseReason = "connection_lost"
	// ReasonReplaced: the same device has connected again.
	ReasonReplaced CloseReason = "replaced"
	// ReasonShutdown: the node is going away; the device should reconnect.
	ReasonShutdown CloseReason = "server_shutdown"
	// ReasonIdle: no traffic in either direction for too long.
	ReasonIdle CloseReason = "idle_timeout"
	// ReasonHandshakeTimeout: the session was not established in time.
	ReasonHandshakeTimeout CloseReason = "handshake_timeout"
	// ReasonSlowConsumer: the device does not take what is sent to it.
	ReasonSlowConsumer CloseReason = "slow_consumer"
	// ReasonTooBig: the device sent a message over the size limit.
	ReasonTooBig CloseReason = "message_too_big"
	// ReasonProtocolError: the device broke the protocol.
	ReasonProtocolError CloseReason = "protocol_error"
	// ReasonUnauthorized: the device may not, or no longer, connect.
	ReasonUnauthorized CloseReason = "unauthorized"
	// ReasonFinished: the platform is done, for example after a goodbye.
	ReasonFinished CloseReason = "finished"
	// ReasonInternal: a failure on the platform side.
	ReasonInternal CloseReason = "internal_error"
)
