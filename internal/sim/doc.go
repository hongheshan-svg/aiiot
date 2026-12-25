// Package sim holds simulated devices. The first is a xiaozhi-esp32: OTA
// check-in, activation, a voice conversation over a pluggable transport and the
// device side of MCP.
//
// It follows the firmware pinned under docs/reference/xiaozhi-esp32 and is used
// to test the server end to end, in process or through cmd/aiiot-sim. Message
// semantics and the scenario (messages.go, session.go) know nothing about the
// framing of a transport (transport.go, websocket.go).
//
// The other is a transparent DTU with Modbus meters behind it (dtu.go,
// meter.go), as specified in docs/protocol-dtu.md.
package sim
