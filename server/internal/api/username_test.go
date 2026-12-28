package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/db"
)

func decodeUser(t *testing.T, resp *http.Response) db.User {
	t.Helper()
	defer resp.Body.Close()
	var u db.User
	_ = json.NewDecoder(resp.Body).Decode(&u)
	return u
}

func errText(resp *http.Response) string {
	defer resp.Body.Close()
	var out struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out.Error
}

func TestUsernameCreateAndEditV051(t *testing.T) {
	ts, _ := setupTestServer(t)
	code, adminTok, admin := login(t, ts.URL, "rootadmin", "supersecret99")
	if code != 200 {
		t.Fatalf("admin login: %d", code)
	}

	resp := doJSON(t, "POST", ts.URL+"/api/auth/register", "", map[string]string{"email": "nope@example.com", "password": "password123", "username": "nope"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("register should stay closed, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSON(t, "POST", ts.URL+"/api/admin/users", adminTok, map[string]string{"email": "a@example.com", "password": "pass1234", "username": "  ReaderOne  ", "nickname": "读者甲"})
	if resp.StatusCode != 201 {
		t.Fatalf("create with username: %d %s", resp.StatusCode, errText(resp))
	}
	one := decodeUser(t, resp)
	if one.Username != "ReaderOne" || one.Nickname != "读者甲" {
		t.Fatalf("username not kept: %+v", one)
	}
	if code, _, _ := login(t, ts.URL, "ReaderOne", "pass1234"); code != 200 {
		t.Fatalf("login with chosen username: %d", code)
	}

	resp = doJSON(t, "POST", ts.URL+"/api/admin/users", adminTok, map[string]string{"email": "b@example.com", "password": "pass1234", "nickname": "读者乙"})
	if resp.StatusCode != 201 {
		t.Fatalf("create random: %d", resp.StatusCode)
	}
	two := decodeUser(t, resp)
	if !strings.HasPrefix(two.Username, "vb_") {
		t.Fatalf("expected random username, got %q", two.Username)
	}

	resp = doJSON(t, "POST", ts.URL+"/api/admin/users", adminTok, map[string]string{"email": "c@example.com", "password": "pass1234", "username": "readerone"})
	if resp.StatusCode != 400 || !strings.Contains(errText(resp), "用户名") {
		t.Fatalf("duplicate username should fail")
	}

	resp = doJSON(t, "POST", ts.URL+"/api/admin/users", adminTok, map[string]string{"email": "d@example.com", "password": "pass1234", "username": "b@example.com"})
	if resp.StatusCode != 400 {
		t.Fatalf("username colliding with email should fail, got %d", resp.StatusCode)
	}

	resp = doJSON(t, "POST", ts.URL+"/api/admin/users", adminTok, map[string]string{"email": "e@example.com", "password": "pass1234", "username": "x"})
	if resp.StatusCode != 400 {
		t.Fatalf("short username should fail, got %d", resp.StatusCode)
	}

	_, userTok, _ := login(t, ts.URL, "ReaderOne", "pass1234")
	resp = doJSON(t, "PUT", ts.URL+"/api/me/profile", userTok, map[string]string{"nickname": "新昵称", "username": "hacked"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("ordinary user username change should be rejected, got %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = doJSON(t, "PUT", ts.URL+"/api/me/profile", userTok, map[string]string{"nickname": "新昵称"})
	if resp.StatusCode != 200 {
		t.Fatalf("nickname update failed: %d", resp.StatusCode)
	}
	prof := decodeUser(t, resp)
	if prof.Username != "ReaderOne" || prof.Nickname != "新昵称" {
		t.Fatalf("profile changed username: %+v", prof)
	}

	resp = doJSON(t, "PUT", ts.URL+"/api/admin/users/"+itoa(one.ID)+"/username", userTok, map[string]string{"username": "nope"})
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("non-admin rename should fail, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSON(t, "PUT", ts.URL+"/api/admin/users/"+itoa(admin.ID)+"/username", adminTok, map[string]string{"username": "otheradmin"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("admin username should be read-only, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSON(t, "PUT", ts.URL+"/api/admin/users/"+itoa(one.ID)+"/username", adminTok, map[string]string{"username": "ReaderRenamed"})
	if resp.StatusCode != 200 {
		t.Fatalf("admin rename failed: %d %s", resp.StatusCode, errText(resp))
	}
	renamed := decodeUser(t, resp)
	if renamed.Username != "ReaderRenamed" || renamed.ID != one.ID {
		t.Fatalf("rename result %+v", renamed)
	}
	if code, _, _ := login(t, ts.URL, "ReaderRenamed", "pass1234"); code != 200 {
		t.Fatalf("login with new username: %d", code)
	}
	if code, _, _ := login(t, ts.URL, "ReaderOne", "pass1234"); code != 401 {
		t.Fatalf("old username should stop working: %d", code)
	}
	if code, _, _ := login(t, ts.URL, "a@example.com", "pass1234"); code != 200 {
		t.Fatalf("email login after rename: %d", code)
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
