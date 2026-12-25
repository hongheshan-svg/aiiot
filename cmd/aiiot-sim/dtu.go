package main

import (
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"

	"github.com/hongheshan-svg/aiiot/internal/sim"
)

// runDTU plays a DTU with simulated power meters until it is interrupted.
func runDTU(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer) int {
	var c sim.DTUConfig
	var key, meters string
	var seed uint64
	fs := flag.NewFlagSet("aiiot-sim dtu", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&c.Address, "addr", "127.0.0.1:9500", "host:port of the DTU listener (dtu.listen)")
	fs.StringVar(&c.Product, "product", "", "product key of the gateway")
	fs.StringVar(&c.Serial, "serial", "", "serial number, the device key of the gateway")
	fs.StringVar(&key, "hmac-key", "", "hex key from `aiiotd device serial-key` (or "+hmacKeyEnv+")")
	fs.StringVar(&meters, "meters", "1,2", "Modbus addresses of the simulated meters")
	fs.Uint64Var(&seed, "seed", 1, "seed of the values")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	usage := func(err error) int {
		fmt.Fprintln(stderr, "aiiot-sim:", err)
		return exitUsage
	}
	if key == "" {
		key = getenv(hmacKeyEnv)
	}
	var err error
	if c.Key, err = hex.DecodeString(key); err != nil {
		return usage(errors.New("the HMAC key is not hexadecimal"))
	}
	for part := range strings.SplitSeq(meters, ",") {
		unit, err := strconv.ParseUint(strings.TrimSpace(part), 10, 8)
		if err != nil || unit < 1 || unit > 247 {
			return usage(fmt.Errorf("-meters: %q is not an address from 1 to 247", part))
		}
		c.Meters = append(c.Meters, sim.DefaultMeter(byte(unit), seed))
	}
	var mu sync.Mutex
	c.Logf = func(format string, a ...any) {
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintf(stderr, format+"\n", a...)
	}
	d, err := sim.NewDTU(c)
	if err != nil {
		return usage(err)
	}
	if err := d.Run(ctx); err != nil {
		fmt.Fprintln(stderr, "aiiot-sim:", err)
		return exitFailed
	}
	return exitOK
}
