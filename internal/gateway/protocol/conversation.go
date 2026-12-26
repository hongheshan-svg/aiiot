package protocol

import "github.com/hongheshan-svg/aiiot/internal/core"

// ConversationSession is an optional interface of a Session whose connection
// stays open between conversations. When the hub hangs up, the runtime ends the
// conversation and keeps the connection.
//
// Such a session reports the end of a conversation, whoever decided it, with a
// core.MediaClose of the direction core.Up that has End set.
type ConversationSession interface {
	// InConversation reports whether a conversation is open.
	InConversation() bool
	// EndConversation ends it and tells the device. It does not block and does
	// nothing without one.
	EndConversation(reason core.CloseReason)
}
