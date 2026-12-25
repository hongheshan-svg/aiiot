// Command aiiotd is the AIIoT platform server.
package main

import (
	"fmt"
	"os"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "aiiotd:", err)
		os.Exit(1)
	}
}
