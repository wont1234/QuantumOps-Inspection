package rbac

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	rbacbiz "github.com/ydcloud-dy/opshub/internal/biz/rbac"
)

type rolesForMiddlewareTest struct{ rbacbiz.RoleRepo }

func (rolesForMiddlewareTest) GetByUserID(_ context.Context, id uint) ([]*rbacbiz.SysRole, error) {
	if id == 1 {
		return []*rbacbiz.SysRole{{Code: "admin", Status: 1}}, nil
	}
	if id == 3 {
		return []*rbacbiz.SysRole{{Code: "admin", Status: 0}}, nil
	}
	return []*rbacbiz.SysRole{{Code: "operator"}}, nil
}

func TestRequireAdminForWrite(t *testing.T) {
	auth := NewAuthMiddleware(NewAuthService("test-secret", rbacbiz.NewRoleUseCase(rolesForMiddlewareTest{})))
	for _, tt := range []struct {
		method string
		userID uint
		want   int
	}{
		{http.MethodGet, 2, http.StatusNoContent},
		{http.MethodPost, 2, http.StatusForbidden},
		{http.MethodPut, 2, http.StatusForbidden},
		{http.MethodDelete, 2, http.StatusForbidden},
		{http.MethodPut, 3, http.StatusForbidden},
		{http.MethodPost, 1, http.StatusNoContent},
	} {
		router := gin.New()
		router.Handle(tt.method, "/resource", func(c *gin.Context) {
			c.Set(UserIdKey, tt.userID)
		}, auth.RequireAdminForWrite(), func(c *gin.Context) {
			c.Status(http.StatusNoContent)
		})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(tt.method, "/resource", nil))
		if rec.Code != tt.want {
			t.Fatalf("%s user %d: status = %d, want %d", tt.method, tt.userID, rec.Code, tt.want)
		}
	}
}

func TestLogoutExpiresSSOCookie(t *testing.T) {
	router := gin.New()
	router.POST("/logout", (&UserService{}).Logout)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/logout", nil))
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "opshub_session" || cookies[0].MaxAge >= 0 || cookies[0].Path != "/" {
		t.Fatalf("SSO cookie was not expired: %v", cookies)
	}
}
