package config

import "time"

// Firmware bounds firmware upgrades, see docs/firmware.md.
type Firmware struct {
	// MaxSize is the largest image that can be uploaded, in bytes.
	MaxSize int64 `yaml:"max_size"`
	// MaxDownloads is how many downloads one node serves at once.
	MaxDownloads int `yaml:"max_downloads"`
	// Attempts is how often a device is offered one version before it counts
	// as failed.
	Attempts int `yaml:"attempts"`
	// AttemptTimeout fails an offer or a restart that brought neither the new
	// version nor a word from the device.
	AttemptTimeout time.Duration `yaml:"attempt_timeout"`
	// PendingTimeout fails an upgrade the device never came for.
	PendingTimeout time.Duration `yaml:"pending_timeout"`
	// LinkTTL is how long a download link works.
	LinkTTL time.Duration `yaml:"link_ttl"`
	// DownloadTimeout bounds one download.
	DownloadTimeout time.Duration `yaml:"download_timeout"`
}

func (f Firmware) validate(fail func(format string, a ...any)) {
	if f.MaxSize < 1<<10 || f.MaxSize > 1<<30 {
		fail("firmware.max_size: must be between 1024 and %d bytes", 1<<30)
	}
	if f.MaxDownloads < 1 {
		fail("firmware.max_downloads: must be at least 1")
	}
	if f.Attempts < 1 || f.Attempts > 10 {
		fail("firmware.attempts: must be 1 to 10")
	}
	for _, d := range []struct {
		key   string
		value time.Duration
	}{{"attempt_timeout", f.AttemptTimeout}, {"pending_timeout", f.PendingTimeout}, {"link_ttl", f.LinkTTL},
		{"download_timeout", f.DownloadTimeout}} {
		if d.value < time.Second {
			fail("firmware.%s: must be at least 1s", d.key)
		}
	}
}
