package core

import "time"

// Codec names an audio encoding.
type Codec string

// CodecOpus is raw Opus packets, one per frame, without a container.
const CodecOpus Codec = "opus"

// AudioParams describes one direction of a media lane. They come from the
// transport or its handshake, so nothing above may assume a frame duration:
// it is 60 ms on a xiaozhi WebSocket and 20 ms over WebRTC.
type AudioParams struct {
	Codec         Codec
	SampleRate    int // Hz
	Channels      int
	FrameDuration time.Duration
}

// MediaParams are the parameters of a media lane, which may differ by
// direction: xiaozhi devices record at 16 kHz and play at 24 kHz.
type MediaParams struct {
	Up   AudioParams // device to platform
	Down AudioParams // platform to device
}

// MediaFrame is one encoded audio frame. It is a Message so that it keeps its
// place among the control messages around it, but it never leaves the node:
// Marshal refuses it.
//
// Whoever passes a frame on gives up Payload. A sender must not reuse the
// buffer, because the frame waits in a queue.
type MediaFrame struct {
	Payload []byte
	// Timestamp is the media time, where the protocol has one, else zero.
	Timestamp time.Duration
	// Lost is how many frames are missing directly before this one. Only
	// lossy transports set it; a decoder conceals that many frames first.
	Lost int
}
