package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/db"
)

func login(t *testing.T, base, identifier, password string) (int, string, db.User) {
	t.Helper()
	resp := doJSON(t, "POST", base+"/api/auth/login", "", map[string]string{"identifier": identifier, "password": password})
	defer resp.Body.Close()
	var out struct {
		Token string  `json:"token"`
		User  db.User `json:"user"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out.Token, out.User
}

func TestUserManagementV011(t *testing.T) {
	ts, store := setupTestServer(t)

	code, adminTok, _ := login(t, ts.URL, "rootadmin", "supersecret99")
	if code != 200 {
		t.Fatalf("admin login failed: %d", code)
	}

	// Public registration disabled
	resp := doJSON(t, "POST", ts.URL+"/api/auth/register", "", map[string]string{"email": "x@example.com", "password": "password123"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected public register 403, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// Existing user created before v0.1.1 (directly in DB) still works
	legacy, err := store.CreateUser("legacy@example.com", "legacypass", "老用户", "")
	if err != nil {
		t.Fatal(err)
	}
	if code, _, _ := login(t, ts.URL, legacy.Username, "legacypass"); code != 200 {
		t.Fatalf("legacy user login failed: %d", code)
	}

	// Admin creates user
	resp = doJSON(t, "POST", ts.URL+"/api/admin/users", adminTok, map[string]string{"email": "new@example.com", "password": "newpass123", "nickname": "新读者"})
	if resp.StatusCode != 201 {
		t.Fatalf("admin create user failed: %d", resp.StatusCode)
	}
	var created db.User
	_ = json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if !strings.HasPrefix(created.Username, "vb_") || created.Role != "user" || created.Nickname != "新读者" {
		t.Fatalf("unexpected created user: %+v", created)
	}
	if code, _, _ := login(t, ts.URL, created.Username, "newpass123"); code != 200 {
		t.Fatalf("new user login by username failed: %d", code)
	}
	code, userTok, _ := login(t, ts.URL, "new@example.com", "newpass123")
	if code != 200 {
		t.Fatalf("new user login by email failed: %d", code)
	}

	// Duplicate email
	resp = doJSON(t, "POST", ts.URL+"/api/admin/users", adminTok, map[string]string{"email": "new@example.com", "password": "newpass123"})
	if resp.StatusCode != 409 {
		t.Fatalf("expected 409 duplicate, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// List users
	resp = doJSON(t, "GET", ts.URL+"/api/admin/users", adminTok, nil)
	var users []db.User
	_ = json.NewDecoder(resp.Body).Decode(&users)
	resp.Body.Close()
	if resp.StatusCode != 200 || len(users) != 3 {
		t.Fatalf("list users failed: %d %+v", resp.StatusCode, users)
	}

	// Non-admin forbidden on user management, webdav, upload
	id := strconvI(created.ID)
	for _, c := range []struct{ m, p string }{
		{"GET", "/api/admin/users"},
		{"POST", "/api/admin/users"},
		{"PUT", "/api/admin/users/" + id + "/password"},
		{"DELETE", "/api/admin/users/" + id},
		{"GET", "/api/settings/webdav"},
		{"PUT", "/api/settings/webdav"},
		{"POST", "/api/settings/webdav/test"},
		{"POST", "/api/books/upload"},
		{"DELETE", "/api/books/1"},
		{"POST", "/api/shelves"},
	} {
		resp = doJSON(t, c.m, ts.URL+c.p, userTok, map[string]string{})
		if resp.StatusCode != 403 {
			t.Fatalf("expected 403 for non-admin %s %s, got %d", c.m, c.p, resp.StatusCode)
		}
		resp.Body.Close()
		resp = doJSON(t, c.m, ts.URL+c.p, "", map[string]string{})
		if resp.StatusCode != 401 {
			t.Fatalf("expected 401 for anonymous %s %s, got %d", c.m, c.p, resp.StatusCode)
		}
		resp.Body.Close()
	}

	// System info must not leak WebDAV URL/username
	resp = doJSON(t, "GET", ts.URL+"/api/system/info", userTok, nil)
	var raw map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&raw)
	resp.Body.Close()
	for k := range raw {
		if strings.Contains(k, "url") || strings.Contains(k, "username") || strings.Contains(k, "password") {
			t.Fatalf("system info leaks %s", k)
		}
	}

	// Admin account protected
	var adminID int64
	for _, u := range users {
		if u.Role == "admin" {
			adminID = u.ID
		}
	}
	resp = doJSON(t, "DELETE", ts.URL+"/api/admin/users/"+strconvI(adminID), adminTok, nil)
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 deleting admin, got %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = doJSON(t, "PUT", ts.URL+"/api/admin/users/"+strconvI(adminID)+"/password", adminTok, map[string]string{"password": "hacked123"})
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 resetting admin password, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// Reset password
	resp = doJSON(t, "PUT", ts.URL+"/api/admin/users/"+id+"/password", adminTok, map[string]string{"password": "resetpass9"})
	if resp.StatusCode != 200 {
		t.Fatalf("reset password failed: %d", resp.StatusCode)
	}
	resp.Body.Close()
	if code, _, _ := login(t, ts.URL, created.Username, "newpass123"); code != 401 {
		t.Fatalf("old password should fail, got %d", code)
	}
	if code, _, _ := login(t, ts.URL, "new@example.com", "resetpass9"); code != 200 {
		t.Fatalf("new password login failed: %d", code)
	}
	resp = doJSON(t, "PUT", ts.URL+"/api/admin/users/"+id+"/password", adminTok, map[string]string{"password": "123"})
	if resp.StatusCode != 400 {
		t.Fatalf("short password should be 400, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// Delete user
	resp = doJSON(t, "DELETE", ts.URL+"/api/admin/users/"+id, adminTok, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("delete user failed: %d", resp.StatusCode)
	}
	resp.Body.Close()
	if code, _, _ := login(t, ts.URL, created.Username, "resetpass9"); code != 401 {
		t.Fatalf("deleted user should not login, got %d", code)
	}
	resp = doJSON(t, "GET", ts.URL+"/api/auth/me", userTok, nil)
	if resp.StatusCode != 401 {
		t.Fatalf("deleted user's token should be rejected, got %d", resp.StatusCode)
	}
	resp.Body.Close()
}
