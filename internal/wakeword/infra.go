package wakeword

import (
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra"
)

// For builds the service of a process from its infrastructure and
// configuration. devices is as in New.
func For(i *infra.Infra, devices *device.Registry) *Service {
	var o Options
	if i.Config != nil {
		v := i.Config.Voice
		o = Options{ConsentVersion: v.WakeConsentVersion, CheckConsentVersion: v.WakeCheckConsentVersion, Retention: v.WakeRecordingRetention, MaxSamples: v.WakeRecordingsPerDevice,
			SettingsMaxAge: v.SettingsMaxAge}
	}
	return New(i.Store, i.Blob, i.Sealer, devices, i.Log, o)
}
