package auth

import (
	"testing"
	"time"

	"github.com/research/specter-reimplementation/internal/domain"
)

func TestAccessTokenRoundTrip(t *testing.T) {
	service := New(nil, "01234567890123456789012345678901", time.Minute, time.Hour)
	tokens, err := service.access(domain.Account{ID: 7, Username: "researcher", Enabled: true, Roles: []string{"viewer"}}, "refresh")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := service.Parse(tokens.JWTToken)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "7" || claims.Username != "researcher" || len(claims.Roles) != 1 || claims.Roles[0] != "viewer" || !HasPermission(claims.Permissions, PermissionSessionsRead) || HasPermission(claims.Permissions, PermissionSessionsManage) {
		t.Fatalf("unexpected claims: %#v", claims)
	}
}

func TestPermissionMatrix(t *testing.T) {
	tests := []struct {
		role             string
		sessionsRead     bool
		sessionsManage   bool
		implantsRead     bool
		implantsGenerate bool
	}{
		{role: "viewer", sessionsRead: true, implantsRead: true},
		{role: "operator", sessionsRead: true, sessionsManage: true, implantsRead: true, implantsGenerate: true},
		{role: "admin", sessionsRead: true, sessionsManage: true, implantsRead: true, implantsGenerate: true},
		{role: "unknown"},
	}
	for _, test := range tests {
		t.Run(test.role, func(t *testing.T) {
			permissions := PermissionsForRoles([]string{test.role})
			if got := HasPermission(permissions, PermissionSessionsRead); got != test.sessionsRead {
				t.Fatalf("sessions read permission=%v, want %v", got, test.sessionsRead)
			}
			if got := HasPermission(permissions, PermissionSessionsManage); got != test.sessionsManage {
				t.Fatalf("sessions manage permission=%v, want %v", got, test.sessionsManage)
			}
			if got := HasPermission(permissions, PermissionImplantsRead); got != test.implantsRead {
				t.Fatalf("implants read permission=%v, want %v", got, test.implantsRead)
			}
			if got := HasPermission(permissions, PermissionImplantsGenerate); got != test.implantsGenerate {
				t.Fatalf("implants generate permission=%v, want %v", got, test.implantsGenerate)
			}
		})
	}
}

func TestRejectsWrongIssuer(t *testing.T) {
	service := New(nil, "01234567890123456789012345678901", time.Minute, time.Hour)
	if _, err := service.Parse("not-a-token"); err == nil {
		t.Fatal("invalid token was accepted")
	}
}
