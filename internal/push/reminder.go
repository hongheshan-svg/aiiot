package push

import (
	"context"

	"github.com/google/uuid"
)

// Reminder tells a user of something that is not an alarm. Firmware upgrades
// may call it some day; nothing implements it yet, and nothing is sent.
type Reminder interface {
	// FirmwareAvailable says that a newer version can be installed on a device
	// of the user.
	FirmwareAvailable(ctx context.Context, userID, deviceID uuid.UUID, version string) error
}
