package iam

import (
	"slices"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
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
	// PlatformServiceManage is to set up the services that are the platform's
	// default, which cost the platform money.
	PlatformServiceManage Permission = "platform_service.manage"
	ProductRead           Permission = "product.read"
	ProductManage         Permission = "product.manage"
	DeviceRead            Permission = "device.read"
	DeviceManage          Permission = "device.manage"
	// DeviceReset is to return a device to "never activated", and DeviceDelete
	// to remove it. Both delete what an owner has on it, for good.
	DeviceReset    Permission = "device.reset"
	DeviceDelete   Permission = "device.delete"
	FirmwareRead   Permission = "firmware.read"
	FirmwareManage Permission = "firmware.manage"
	AgentRead      Permission = "agent.read"
	AgentManage    Permission = "agent.manage"
	AppUserRead    Permission = "app_user.read"
	AppUserManage  Permission = "app_user.manage"
	// AppUserErase is to delete an app user and everything of theirs.
	AppUserErase Permission = "app_user.erase"
	// DeviceControl is to send commands to devices: writes and service calls.
	DeviceControl Permission = "device.control"
	// DeviceDebug is to watch live what a device sends and receives.
	DeviceDebug Permission = "device.debug"
	AlarmRead   Permission = "alarm.read"
	// AlarmManage is to acknowledge alarms and to change alarm rules.
	AlarmManage Permission = "alarm.manage"
	GroupRead   Permission = "group.read"
	GroupManage Permission = "group.manage"
	UsageRead   Permission = "usage.read"
	// ConversationRead opens what people, mostly children, have said to their
	// devices. No role has it: an account holds it only when it was granted to
	// that account.
	ConversationRead Permission = "conversation.read"
	// WakeRecordingExport takes out the recordings of wake words that owners
	// agreed to give. It is granted to single accounts, like ConversationRead.
	WakeRecordingExport Permission = "wake_recording.export"
	AuditRead           Permission = "audit.read"
)

var (
	viewing = []Permission{BrandRead, ProductRead, DeviceRead, AlarmRead, GroupRead, FirmwareRead, AgentRead, UsageRead}
	running = []Permission{ProductManage, DeviceManage, DeviceControl, DeviceDebug, AlarmManage, GroupManage,
		FirmwareManage, AgentManage, AppUserRead, AppUserManage}
	owning = []Permission{AccountRead, AccountManage, BrandManage, CredentialRead, CredentialManage, AuditRead, AppUserErase, DeviceReset, DeviceDelete}

	// grantable is the closed set of permissions that are granted to an account
	// on its own. The schema of AdminUser accepts no others.
	grantable = []Permission{ConversationRead, WakeRecordingExport}

	// rolePermissions is the whole authorisation table.
	rolePermissions = map[Role][]Permission{
		Viewer:        viewing,
		Operator:      slices.Concat(viewing, running),
		TenantAdmin:   slices.Concat(viewing, running, owning),
		PlatformAdmin: slices.Concat(viewing, running, owning, []Permission{TenantRead, TenantManage, PlatformServiceManage}),
	}
)

// Allows reports whether the role has the permission.
func Allows(r Role, p Permission) bool { return slices.Contains(rolePermissions[r], p) }

// Grantable reports whether p can be granted to a single account.
func Grantable(p Permission) bool { return slices.Contains(grantable, p) }

// Known reports whether p is one of the codes above.
func Known(p Permission) bool { return Allows(PlatformAdmin, p) || Grantable(p) }

// AccountAllows reports whether the account has the permission, by its role or
// by a grant of its own. a must have been read for the request at hand, so that
// a revoked grant ends at once.
func AccountAllows(a *ent.AdminUser, p Permission) bool {
	return Allows(a.Role, p) || Grantable(p) && slices.Contains(a.Grants, string(p))
}

// Effective lists what the account may do, sorted.
func Effective(a *ent.AdminUser) []Permission {
	out := Permissions(a.Role)
	for _, g := range a.Grants {
		if p := Permission(g); Grantable(p) && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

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
