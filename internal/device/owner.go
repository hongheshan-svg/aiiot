package device

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
)

// OwnerDisabled reports whether the account of the device's owner is disabled.
// Nothing said to such a device is stored or shown.
func OwnerDisabled(ctx context.Context, s *store.Store, id uuid.UUID) (bool, error) {
	ok, err := s.Client(ctx).DeviceBinding.Query().Where(devicebinding.DeviceID(id),
		devicebinding.RoleEQ(devicebinding.RoleOwner),
		devicebinding.HasUserWith(enduser.StatusEQ(enduser.StatusDisabled))).Exist(ctx)
	if err != nil {
		return false, fmt.Errorf("device: read the owner: %w", err)
	}
	return ok, nil
}
