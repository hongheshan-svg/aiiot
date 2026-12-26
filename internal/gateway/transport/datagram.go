package transport

import "time"

// MediaOffer is what a device needs to open the media lane of one conversation
// of a DatagramLink.
type MediaOffer struct {
	// Host and Port are where the device sends its datagrams.
	Host string
	Port int
	// Key is the AES-128 key and Nonce the 16 byte header template of the
	// packets, both new for every conversation.
	Key, Nonce []byte
}

// DatagramLink is a Link whose control lane stays open between conversations
// and whose media lane is opened for one conversation at a time, as with MQTT
// and UDP. Its methods are safe for concurrent use.
type DatagramLink interface {
	Link
	// OpenMedia opens the media lane, closing the one before it. Read returns
	// the device's audio in the order it was sent, with Lost set where some is
	// missing. probe says
	// that the device checks the path with authenticated probes.
	OpenMedia(probe bool, frame time.Duration) (MediaOffer, error)
	// CloseMedia closes the media lane; queued media is forgotten. With notify,
	// Read returns a Control frame without data, in order with the rest, so
	// that whoever reads learns of an end that somebody else decided.
	CloseMedia(notify bool)
}

// KeepAliveLink is a Link that finds out by itself that its peer is gone, so
// that silence alone does not end it.
type KeepAliveLink interface {
	KeepsAlive() bool
}

// Datagram returns the link of the connection if it is a DatagramLink.
func (c *Conn) Datagram() (DatagramLink, bool) {
	l, ok := c.link.(DatagramLink)
	return l, ok
}

// KeepsAlive reports whether the link is a KeepAliveLink that says so.
func (c *Conn) KeepsAlive() bool {
	l, ok := c.link.(KeepAliveLink)
	return ok && l.KeepsAlive()
}
