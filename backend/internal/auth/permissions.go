package auth

// Permission is one thing a role may do. Anything not listed is denied.
type Permission string

// Permissions that exist so far. Later steps add theirs here.
const (
	PermDashboardView Permission = "dashboard.view"
	PermSystemView    Permission = "system.view"
	PermTeamView      Permission = "team.view"
	PermTeamManage    Permission = "team.manage"
	PermAuditView     Permission = "audit.view"
)

// Role names, as stored in admin.staff_users.role.
const (
	RoleOwner      = "owner"
	RoleAdmin      = "admin"
	RoleEditor     = "editor"
	RoleOperations = "operations"
	RoleFinance    = "finance"
	RoleViewer     = "viewer"
)

// allPermissions lists every permission in a stable order.
var allPermissions = []Permission{PermDashboardView, PermSystemView, PermTeamView, PermTeamManage, PermAuditView}

var staffPermissions = []Permission{PermDashboardView, PermSystemView}

var rolePermissions = map[string][]Permission{
	RoleOwner:      allPermissions,
	RoleAdmin:      allPermissions,
	RoleEditor:     staffPermissions,
	RoleOperations: staffPermissions,
	RoleFinance:    staffPermissions,
	RoleViewer:     staffPermissions,
}

// Can reports whether role has permission p. Unknown roles and unknown
// permissions are denied.
func Can(role string, p Permission) bool {
	for _, have := range rolePermissions[role] {
		if have == p {
			return true
		}
	}
	return false
}

// PermissionsFor lists what a role may do, as strings for the session body.
func PermissionsFor(role string) []string {
	have := rolePermissions[role]
	out := make([]string, 0, len(have))
	for _, p := range have {
		out = append(out, string(p))
	}
	return out
}

// ValidRole reports whether role is one of the six roles.
func ValidRole(role string) bool {
	_, ok := rolePermissions[role]
	return ok
}
