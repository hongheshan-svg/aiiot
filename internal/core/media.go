package core

import "time"

// Codec names an audio encoding.
type Codec string

// CodecOpus is raw Opus packets, one per frame, without a container.
const CodecOpus Codec = "opus"

// AudioParams describes the audio of one direction of a media lane. They come from the
// transport or its handshake, so nothing above may assume a frame duration:
// it is 60 ms on a xiaozhi WebSocket and 20 ms over WebRTC.
type AudioParams struct {
	Codec         Codec
	SampleRate    int // Hz
	Channels      int
	FrameDuration time.Duration
}

// Track is one of the streams that share a media lane. Audio is the zero value,
// so what says nothing about a track is about audio.
type Track string

// The tracks.
const (
	TrackAudio Track = ""
	TrackVideo Track = "video"
)

// String implements fmt.Stringer, for logs.
func (t Track) String() string {
	if t == TrackAudio {
		return "audio"
	}
	return string(t)
}

// VideoCodec names a video encoding.
type VideoCodec string

// The video codecs.
const (
	VideoH264  VideoCodec = "h264"
	VideoVP8   VideoCodec = "vp8"
	VideoMJPEG VideoCodec = "mjpeg"
)

// VideoParams describes a video track.
type VideoParams struct {
	Codec     VideoCodec
	Width     int     // pixels
	Height    int     // pixels
	FrameRate float64 // frames per second
}

// MediaParams are the parameters of a media lane, which may differ by
// direction: xiaozhi devices record at 16 kHz and play at 24 kHz.
type MediaParams struct {
	Up   AudioParams // device to platform
	Down AudioParams // platform to device
	// UpVideo describes the video track from the device. It is the zero value,
	// with no Codec, when there is none.
	UpVideo VideoParams
}

// MediaFrame is one encoded frame of audio or video. It is a Message so that it keeps its
// place among the control messages around it, but it never leaves the node:
// Marshal refuses it.
//
// Whoever passes a frame on gives up Payload. A sender must not reuse the
// buffer, because the frame waits in a queue.
type MediaFrame struct {
	// Track says what Payload holds. Check it before decoding.
	Track   Track
	Payload []byte
	// Key marks a video frame that can be decoded without earlier ones. Every
	// audio frame can, and leaves Key false: ask Keyframe.
	Key bool
	// Timestamp is the media time, where the protocol has one, else zero.
	Timestamp time.Duration
	// Lost is how many frames are missing directly before this one. Only
	// lossy transports set it; a decoder conceals that many frames first.
	Lost int
}

// Keyframe reports whether the frame can be decoded without earlier ones.
func (f MediaFrame) Keyframe() bool { return f.Track == TrackAudio || f.Key }
