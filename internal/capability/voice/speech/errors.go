// Package speech holds what speech recognition and synthesis share beyond
// package provider: the event stream behind their sessions, the errors of a
// session's state and the reading of language tags.
package speech

import "errors"

var (
	// ErrClosed is returned by a session after Close.
	ErrClosed = errors.New("speech: session closed")
	// ErrFinished is returned by Write after Finish.
	ErrFinished = errors.New("speech: write after Finish")
)
