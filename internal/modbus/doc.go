// Package modbus is a Modbus master: the protocol data units of the read and
// write functions, RTU framing, a client that keeps one request in flight on a
// link, the decoding of register values and a planner that merges registers
// into requests. It knows nothing about the platform.
//
// It is made for links such as a DTU on a mobile network, where the silence
// between two frames means nothing: a response is delimited by its function code
// and length field and checked with its CRC, never by timing.
package modbus
