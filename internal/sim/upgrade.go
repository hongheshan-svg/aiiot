package sim

// How simulated devices install firmware, and how they fail at it.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"
)

// UpgradeBehavior says what a simulated device does with an upgrade.
type UpgradeBehavior string

// The behaviours. The zero value leaves an upgrade aside.
const (
	UpgradeSkip    UpgradeBehavior = ""
	UpgradeInstall UpgradeBehavior = "install"
	// UpgradeBrokenDownload loses the connection half way.
	UpgradeBrokenDownload UpgradeBehavior = "broken-download"
	// UpgradeNoBoot installs an image that does not come up: the bootloader
	// goes back to the old one.
	UpgradeNoBoot UpgradeBehavior = "no-boot"
	// UpgradeOldVersion comes up reporting the version it had.
	UpgradeOldVersion UpgradeBehavior = "old-version"
	// UpgradeVanish restarts and is not heard of again.
	UpgradeVanish UpgradeBehavior = "vanish"
)

// ParseUpgradeBehavior checks the name of a behaviour.
func ParseUpgradeBehavior(s string) (UpgradeBehavior, error) {
	b := UpgradeBehavior(s)
	if !slices.Contains([]UpgradeBehavior{UpgradeSkip, UpgradeInstall, UpgradeBrokenDownload, UpgradeNoBoot,
		UpgradeOldVersion, UpgradeVanish}, b) {
		return "", fmt.Errorf("sim: unknown upgrade behaviour %q", s)
	}
	return b, nil
}

// ErrVanished is returned by a device that never came back from an upgrade.
var ErrVanished = errors.New("sim: the device did not come back from the upgrade")

var errBrokenDownload = errors.New("sim: the download broke off")

// maxInstalls bounds the upgrades of one boot: a platform that offers for ever
// is found out.
const maxInstalls = 5

// Download is what a device fetched.
type Download struct {
	Size   int64
	SHA256 string
}

// download fetches an image as the firmware does: the length must be announced
// and all of it must arrive. broken gives up half way.
func download(ctx context.Context, client *http.Client, url string, broken bool) (Download, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Download{}, err
	}
	res, err := client.Do(req)
	if err != nil {
		// The address holds the token of the download.
		return Download{}, errors.New("sim: the download failed to start")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Download{}, fmt.Errorf("sim: download: status %d", res.StatusCode)
	}
	if res.ContentLength <= 0 {
		return Download{}, errors.New("sim: download: no Content-Length")
	}
	want := res.ContentLength
	if broken {
		want /= 2
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(res.Body, want))
	switch {
	case broken:
		return Download{}, errBrokenDownload
	case err != nil || n != res.ContentLength:
		return Download{}, fmt.Errorf("sim: download: %d of %d bytes", n, res.ContentLength)
	}
	return Download{Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

// Version is the firmware the device runs.
func (d *Device) Version() string { return d.cfg.Identity.Version }

// install plays one upgrade offered at check-in and reports whether the device
// restarted, and so checks in again.
func (d *Device) install(ctx context.Context, fw *Firmware) (restarted bool, err error) {
	behavior := d.cfg.Upgrade
	got, err := download(ctx, d.cfg.HTTPClient, fw.URL, behavior == UpgradeBrokenDownload)
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		// The firmware goes on with the old version.
		d.warnf(err.Error(), map[string]any{"version": fw.Version})
		return false, nil
	}
	d.emit(Event{Dir: DirLocal, Type: "upgrade", State: string(behavior), Size: int(got.Size),
		Detail: map[string]any{"version": fw.Version, "sha256": got.SHA256}})
	switch behavior {
	case UpgradeVanish:
		return false, ErrVanished
	case UpgradeInstall:
		d.logf("installed %s, restarting", fw.Version)
		d.cfg.Identity.Version = fw.Version
		d.mcp.version = fw.Version
	default:
		d.logf("restarting with %s still", d.cfg.Identity.Version)
	}
	return true, nil
}
