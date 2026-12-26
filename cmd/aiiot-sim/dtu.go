package main

import (
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/hongheshan-svg/aiiot/internal/sim"
)

// runDTU plays a DTU with simulated power meters until it is interrupted.
func runDTU(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer) int {
	var c sim.DTUConfig
	var key, meters, caFile, upgrade string
	var seed uint64
	var holds holdFlags
	fs := flag.NewFlagSet("aiiot-sim dtu", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&c.Address, "addr", "127.0.0.1:9500", "host:port of the DTU listener (dtu.listen, or dtu.tls.listen with -tls-ca)")
	fs.StringVar(&caFile, "tls-ca", "", "connect with TLS and verify the server against this PEM file")
	fs.StringVar(&c.Product, "product", "", "product key of the gateway")
	fs.StringVar(&c.Serial, "serial", "", "serial number, the device key of the gateway")
	fs.StringVar(&key, "hmac-key", "", "hex key from `aiiotd device serial-key` (or "+hmacKeyEnv+")")
	fs.StringVar(&meters, "meters", "1,2", "Modbus addresses of the simulated meters")
	fs.Uint64Var(&seed, "seed", 1, "seed of the values")
	fs.Var(&holds, "hold", "unit:address=value, a holding register that keeps this raw value; repeat for more")
	fs.StringVar(&c.Firmware, "firmware-version", "", "take firmware upgrades, running this version; empty for a transparent DTU")
	fs.StringVar(&c.Board, "board", "", "board type, with -firmware-version")
	fs.StringVar(&upgrade, "upgrade", string(sim.UpgradeInstall), "what to do with an offered firmware: install, "+
		"broken-download, no-boot, old-version or vanish")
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
	if c.Upgrade, err = sim.ParseUpgradeBehavior(upgrade); err != nil {
		return usage(err)
	}
	if caFile != "" {
		if c.TLS, err = sim.TLSConfig(caFile); err != nil {
			return usage(err)
		}
	}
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
	for _, h := range holds {
		i := slices.IndexFunc(c.Meters, func(m *sim.Meter) bool { return m.Unit == h.unit })
		if i < 0 {
			return usage(fmt.Errorf("-hold: there is no meter %d in -meters", h.unit))
		}
		c.Meters[i].SetHolding(h.address, h.value)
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

// holdFlags are the registers of the -hold flags.
type holdFlags []hold

type hold struct {
	unit           byte
	address, value uint16
}

func (f *holdFlags) String() string { return "" }

func (f *holdFlags) Set(s string) error {
	unit, rest, ok1 := strings.Cut(s, ":")
	address, value, ok2 := strings.Cut(rest, "=")
	u, err1 := strconv.ParseUint(unit, 10, 8)
	a, err2 := strconv.ParseUint(address, 10, 16)
	v, err3 := strconv.ParseUint(value, 10, 16)
	if !ok1 || !ok2 || err1 != nil || err2 != nil || err3 != nil {
		return fmt.Errorf("%q is not unit:address=value, such as 1:0=2500", s)
	}
	*f = append(*f, hold{byte(u), uint16(a), uint16(v)})
	return nil
}
