package api_test

import "testing"

// slots bounds how many tests run at once: each has a server and databases of
// its own, and timeouts must not be reached because the machine is busy.
var slots = make(chan struct{}, 4)

// parallel runs a test beside the others that have asked to.
func parallel(t *testing.T) {
	t.Helper()
	t.Parallel()
	slots <- struct{}{}
	t.Cleanup(func() { <-slots })
}
