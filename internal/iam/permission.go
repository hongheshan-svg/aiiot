package iam

import (
	"slices"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/adminuser"
)

// Role is the role of a console account.
type Role = adminuser.Role

// The four roles.
const (
	PlatformAdmin = adminuser.RolePlatformAdmin
	TenantAdmin   = adminuser.RoleTenantAdmin
	Operator      = adminuser.RoleOperator
	Viewer        = adminuser.RoleViewer
)

// Permission is what one console operation requires. Read permissions never
// change anything.
type Permission string

// The permission codes. Operations of resources that are still to come already
// have theirs here, so that they are granted in one place.
const (
	TenantRead   Permission = "tenant.read" // all tenants
	TenantManage Permission = "tenant.manage"

	AccountRead   Permission = "account.read"
	AccountManage Permission = "account.manage"

	BrandRead        Permission = "brand.read"
	BrandManage      Permission = "brand.manage"
	CredentialRead   Permission = "credential.read"
	CredentialManage Permission = "credential.manage"
	ProductRead      Permission = "product.read"
	ProductManage    Permission = "product.manage"
	DeviceRead       Permission = "device.read"
	DeviceManage     Permission = "device.manage"
	FirmwareRead     Permission = "firmware.read"
	FirmwareManage   Permission = "firmware.manage"
	AgentRead        Permission = "agent.read"
	AgentManage      Permission = "agent.manage"
	AppUserRead      Permission = "app_user.read"
	AppUserManage    Permission = "app_user.manage"
	// DeviceControl is to send commands to devices: writes and service calls.
	DeviceControl Permission = "device.control"
	AlarmRead     Permission = "alarm.read"
	// AlarmManage is to acknowledge alarms and to change alarm rules.
	AlarmManage Permission = "alarm.manage"
	GroupRead   Permission = "group.read"
	GroupManage Permission = "group.manage"
	UsageRead   Permission = "usage.read"
	AuditRead   Permission = "audit.read"
)

var (
	viewing = []Permission{BrandRead, ProductRead, DeviceRead, AlarmRead, GroupRead, FirmwareRead, AgentRead, UsageRead}
	running = []Permission{ProductManage, DeviceManage, DeviceControl, AlarmManage, GroupManage,
		FirmwareManage, AgentManage, AppUserRead, AppUserManage}
	owning = []Permission{AccountRead, AccountManage, BrandManage, CredentialRead, CredentialManage, AuditRead}

	// rolePermissions is the whole authorisation table.
	rolePermissions = map[Role][]Permission{
		Viewer:        viewing,
		Operator:      slices.Concat(viewing, running),
		TenantAdmin:   slices.Concat(viewing, running, owning),
		PlatformAdmin: slices.Concat(viewing, running, owning, []Permission{TenantRead, TenantManage}),
	}
)

// Allows reports whether the role has the permission.
func Allows(r Role, p Permission) bool { return slices.Contains(rolePermissions[r], p) }

// Known reports whether p is one of the codes above.
func Known(p Permission) bool { return Allows(PlatformAdmin, p) }

// Permissions lists the codes of a role, sorted.
func Permissions(r Role) []Permission {
	out := slices.Clone(rolePermissions[r])
	slices.Sort(out)
	return out
}

// manageable reports whether an account of role actor may create and change
// accounts of role target. Whether the target is in reach at all is decided by
// the tenant of the context.
func manageable(actor, target Role) bool {
	switch actor {
	case PlatformAdmin:
		return true
	case TenantAdmin:
		return target == Operator || target == Viewer
	}
	return false
}
