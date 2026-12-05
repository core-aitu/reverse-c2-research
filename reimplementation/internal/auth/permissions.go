package auth

import "sort"

type Permission string

const (
	PermissionSessionsRead     Permission = "sessions.read"
	PermissionSessionsManage   Permission = "sessions.manage"
	PermissionImplantsRead     Permission = "implants.read"
	PermissionImplantsGenerate Permission = "implants.generate"
)

func PermissionsForRoles(roles []string) []Permission {
	seen := make(map[Permission]struct{}, 4)
	for _, role := range roles {
		switch role {
		case "admin", "operator":
			seen[PermissionSessionsRead] = struct{}{}
			seen[PermissionSessionsManage] = struct{}{}
			seen[PermissionImplantsRead] = struct{}{}
			seen[PermissionImplantsGenerate] = struct{}{}
		case "viewer":
			seen[PermissionSessionsRead] = struct{}{}
			seen[PermissionImplantsRead] = struct{}{}
		}
	}
	permissions := make([]Permission, 0, len(seen))
	for permission := range seen {
		permissions = append(permissions, permission)
	}
	sort.Slice(permissions, func(i, j int) bool { return permissions[i] < permissions[j] })
	return permissions
}

func HasPermission(permissions []Permission, expected Permission) bool {
	for _, permission := range permissions {
		if permission == expected {
			return true
		}
	}
	return false
}
