package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/research/specter-reimplementation/internal/auth"
)

func TestSessionPermissionMiddleware(t *testing.T) {
	const secret = "01234567890123456789012345678901"
	server := &Server{auth: auth.New(nil, secret, time.Minute, time.Hour)}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	tests := []struct {
		name       string
		roles      []string
		permission auth.Permission
		want       int
	}{
		{name: "anonymous", permission: auth.PermissionSessionsRead, want: http.StatusUnauthorized},
		{name: "viewer reads", roles: []string{"viewer"}, permission: auth.PermissionSessionsRead, want: http.StatusNoContent},
		{name: "viewer cannot manage", roles: []string{"viewer"}, permission: auth.PermissionSessionsManage, want: http.StatusForbidden},
		{name: "operator manages", roles: []string{"operator"}, permission: auth.PermissionSessionsManage, want: http.StatusNoContent},
		{name: "admin manages", roles: []string{"admin"}, permission: auth.PermissionSessionsManage, want: http.StatusNoContent},
		{name: "anonymous cannot read implants", permission: auth.PermissionImplantsRead, want: http.StatusUnauthorized},
		{name: "viewer reads implants", roles: []string{"viewer"}, permission: auth.PermissionImplantsRead, want: http.StatusNoContent},
		{name: "viewer cannot generate implants", roles: []string{"viewer"}, permission: auth.PermissionImplantsGenerate, want: http.StatusForbidden},
		{name: "operator generates implants", roles: []string{"operator"}, permission: auth.PermissionImplantsGenerate, want: http.StatusNoContent},
		{name: "admin generates implants", roles: []string{"admin"}, permission: auth.PermissionImplantsGenerate, want: http.StatusNoContent},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/gateway/sessions", nil)
			if test.roles != nil {
				claims := auth.Claims{
					Username: "test", Roles: test.roles, Permissions: auth.PermissionsForRoles(test.roles),
					RegisteredClaims: jwt.RegisteredClaims{
						Issuer: "specter-reimplementation", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
					},
				}
				token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
				if err != nil {
					t.Fatal(err)
				}
				request.Header.Set("Authorization", "Bearer "+token)
			}
			response := httptest.NewRecorder()
			server.requirePermission(test.permission, next).ServeHTTP(response, request)
			if response.Code != test.want {
				t.Fatalf("status=%d want=%d", response.Code, test.want)
			}
		})
	}
}
