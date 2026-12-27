package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/api"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/config"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/db"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

func newMockWebDAV(t *testing.T, expectedUser, expectedPass string) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	files := map[string][]byte{}
	dirs := map[string]bool{"/": true}

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != expectedUser || p != expectedPass {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case "PROPFIND":
			clean := strings.TrimRight(r.URL.Path, "/")
			if clean == "" {
				clean = "/"
			}
			if dirs[clean] || dirs[clean+"/"] {
				w.WriteHeader(http.StatusMultiStatus)
				return
			}
			w.WriteHeader(http.StatusNotFound)
		case "MKCOL":
			clean := strings.TrimRight(r.URL.Path, "/")
			dirs[clean] = true
			w.WriteHeader(http.StatusCreated)
		case http.MethodPut:
			data, _ := io.ReadAll(r.Body)
			files[r.URL.Path] = data
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			data, exists := files[r.URL.Path]
			if !exists {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
		case http.MethodDelete:
			delete(files, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
}

func setupTestServer(t *testing.T) (*httptest.Server, *db.Store) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("DB_DIR", dir)
	t.Setenv("ADMIN_USERNAME", "rootadmin")
	t.Setenv("ADMIN_PASSWORD", "supersecret99")
	t.Setenv("ADMIN_EMAIL", "boss@linuxacme.com")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	store, err := db.Open(cfg.DBDir, cfg.JWTSecret)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	if err := store.EnsureAdmin(cfg.AdminUsername, cfg.AdminPassword, cfg.AdminEmail); err != nil {
		t.Fatalf("EnsureAdmin: %v", err)
	}
	srv := api.NewServer(cfg, store, nil)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, store
}

func doJSON(t *testing.T, method, url, token string, body any) *http.Response {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestEndToEndWorkflow(t *testing.T) {
	ts, _ := setupTestServer(t)
	wd := newMockWebDAV(t, "davuser", "davpass")
	defer wd.Close()

	// 1. Admin login by username AND by email
	resp := doJSON(t, "POST", ts.URL+"/api/auth/login", "", map[string]string{
		"identifier": "rootadmin",
		"password":   "supersecret99",
	})
	if resp.StatusCode != 200 {
		t.Fatalf("admin login by username failed: %d", resp.StatusCode)
	}
	var adminLogin struct {
		Token string  `json:"token"`
		User  db.User `json:"user"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&adminLogin)
	resp.Body.Close()
	if adminLogin.User.Role != "admin" {
		t.Fatalf("expected admin role, got %s", adminLogin.User.Role)
	}

	resp = doJSON(t, "POST", ts.URL+"/api/auth/login", "", map[string]string{
		"identifier": "boss@linuxacme.com",
		"password":   "supersecret99",
	})
	if resp.StatusCode != 200 {
		t.Fatalf("admin login by email failed: %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 2. Register normal user -> random username, login by email & username
	resp = doJSON(t, "POST", ts.URL+"/api/admin/users", adminLogin.Token, map[string]string{
		"email":    "reader@example.com",
		"password": "password123",
		"nickname": "爱看书的人",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("admin create user failed: %d", resp.StatusCode)
	}
	var createdUser db.User
	_ = json.NewDecoder(resp.Body).Decode(&createdUser)
	resp.Body.Close()
	var userReg struct {
		Token string  `json:"token"`
		User  db.User `json:"user"`
	}
	userReg.User = createdUser
	if !strings.HasPrefix(userReg.User.Username, "vb_") || len(userReg.User.Username) != 11 {
		t.Fatalf("expected random vb_ username, got %q", userReg.User.Username)
	}
	if userReg.User.Role != "user" {
		t.Fatalf("expected user role, got %s", userReg.User.Role)
	}

	// Login with generated random username
	resp = doJSON(t, "POST", ts.URL+"/api/auth/login", "", map[string]string{
		"identifier": userReg.User.Username,
		"password":   "password123",
	})
	if resp.StatusCode != 200 {
		t.Fatalf("login with random username failed: %d", resp.StatusCode)
	}
	_ = json.NewDecoder(resp.Body).Decode(&userReg)
	resp.Body.Close()

	// Update profile nickname & upload avatar
	resp = doJSON(t, "PUT", ts.URL+"/api/me/profile", userReg.Token, map[string]string{"nickname": "书虫一号"})
	if resp.StatusCode != 200 {
		t.Fatalf("update profile failed: %d", resp.StatusCode)
	}
	resp.Body.Close()

	var avBuf bytes.Buffer
	mw := multipart.NewWriter(&avBuf)
	fw, _ := mw.CreateFormFile("avatar", "pic.png")
	_, _ = fw.Write([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A})
	mw.Close()
	avReq, _ := http.NewRequest("POST", ts.URL+"/api/me/avatar", &avBuf)
	avReq.Header.Set("Authorization", "Bearer "+userReg.Token)
	avReq.Header.Set("Content-Type", mw.FormDataContentType())
	avResp, err := http.DefaultClient.Do(avReq)
	if err != nil || avResp.StatusCode != 200 {
		t.Fatalf("avatar upload failed: %v %d", err, avResp.StatusCode)
	}
	var updatedUser db.User
	_ = json.NewDecoder(avResp.Body).Decode(&updatedUser)
	avResp.Body.Close()
	if !strings.HasPrefix(updatedUser.AvatarURL, "/api/avatars/") {
		t.Fatalf("unexpected avatar url: %s", updatedUser.AvatarURL)
	}

	// 3. Non-admin cannot configure WebDAV or create shelf or upload book
	resp = doJSON(t, "POST", ts.URL+"/api/shelves", userReg.Token, map[string]string{"name": "非法书架"})
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 for non-admin shelf creation, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 4. Admin configures & tests WebDAV
	resp = doJSON(t, "PUT", ts.URL+"/api/settings/webdav", adminLogin.Token, map[string]string{
		"url":      wd.URL,
		"username": "davuser",
		"password": "davpass",
		"base_dir": "/VoiletBook",
	})
	if resp.StatusCode != 200 {
		t.Fatalf("save webdav failed: %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSON(t, "POST", ts.URL+"/api/settings/webdav/test", adminLogin.Token, map[string]string{})
	if resp.StatusCode != 200 {
		t.Fatalf("test webdav failed: %d", resp.StatusCode)
	}
	var testRes struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&testRes)
	resp.Body.Close()
	if !testRes.OK {
		t.Fatalf("expected WebDAV test OK, got: %+v", testRes)
	}

	// 5. Admin creates a shelf
	resp = doJSON(t, "POST", ts.URL+"/api/shelves", adminLogin.Token, map[string]string{
		"name":        "科幻世界",
		"description": "硬核科幻收藏",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create shelf failed: %d", resp.StatusCode)
	}
	var shelf db.Bookshelf
	_ = json.NewDecoder(resp.Body).Decode(&shelf)
	resp.Body.Close()

	// 6. Admin uploads 2 books (Zebra & Alpha in GBK) to test sorting & GBK decoding
	uploadBook := func(token, filename, title, author string, shelfID int64, data []byte) (*http.Response, *db.Book) {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		_ = w.WriteField("title", title)
		_ = w.WriteField("author", author)
		if shelfID > 0 {
			_ = w.WriteField("shelf_id", "1")
		}
		part, _ := w.CreateFormFile("file", filename)
		_, _ = part.Write(data)
		w.Close()
		req, _ := http.NewRequest("POST", ts.URL+"/api/books/upload", &buf)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", w.FormDataContentType())
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if r.StatusCode == 201 {
			var b db.Book
			_ = json.NewDecoder(r.Body).Decode(&b)
			return r, &b
		}
		return r, nil
	}

	// Non-admin upload must be 403
	rDeny, _ := uploadBook(userReg.Token, "denied.txt", "Denied", "", 0, []byte("no"))
	if rDeny.StatusCode != 403 {
		t.Fatalf("expected 403 for non-admin upload, got %d", rDeny.StatusCode)
	}
	rDeny.Body.Close()

	// Upload "Zebra.pdf" then "Alpha.txt" (GBK encoded Chinese)
	r1, b1 := uploadBook(adminLogin.Token, "zebra.pdf", "Zebra Manual", "Author Z", shelf.ID, []byte("%PDF-1.4 dummy"))
	r1.Body.Close()
	if b1 == nil {
		t.Fatalf("upload zebra.pdf failed: %d", r1.StatusCode)
	}

	gbkBytes, _, _ := transform.Bytes(simplifiedchinese.GB18030.NewEncoder(), []byte("第一章 银河帝国的兴起"))
	r2, b2 := uploadBook(adminLogin.Token, "alpha.txt", "Alpha 银河", "阿西莫夫", shelf.ID, gbkBytes)
	r2.Body.Close()
	if b2 == nil {
		t.Fatalf("upload alpha.txt failed: %d", r2.StatusCode)
	}

	// 7. List books -> must be sorted by title (Alpha before Zebra)
	resp = doJSON(t, "GET", ts.URL+"/api/books", userReg.Token, nil)
	var books []db.Book
	_ = json.NewDecoder(resp.Body).Decode(&books)
	resp.Body.Close()
	if len(books) != 2 || books[0].Title != "Alpha 银河" || books[1].Title != "Zebra Manual" {
		t.Fatalf("books not sorted by title: %+v", books)
	}

	// 8. Toggle favorite as normal user & filter favorites
	resp = doJSON(t, "POST", ts.URL+"/api/books/"+strconvI(b2.ID)+"/favorite", userReg.Token, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("toggle favorite failed: %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSON(t, "GET", ts.URL+"/api/books?favorites=1", userReg.Token, nil)
	var favs []db.Book
	_ = json.NewDecoder(resp.Body).Decode(&favs)
	resp.Body.Close()
	if len(favs) != 1 || favs[0].ID != b2.ID || !favs[0].IsFavorite {
		t.Fatalf("expected 1 favorite book, got: %+v", favs)
	}

	// 9. Read TXT book -> verify GBK auto-decoded to UTF-8 Chinese!
	resp = doJSON(t, "GET", ts.URL+"/api/books/"+strconvI(b2.ID)+"/text", userReg.Token, nil)
	var txtRes struct {
		Content string `json:"content"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&txtRes)
	resp.Body.Close()
	if !strings.Contains(txtRes.Content, "第一章 银河帝国的兴起") {
		t.Fatalf("GBK decoding failed, got: %q", txtRes.Content)
	}

	// 10. Verify PDF & EPUB reader HTML endpoints return 200
	resp = doJSON(t, "GET", ts.URL+"/reader/pdf/"+strconvI(b1.ID)+"?token="+userReg.Token, "", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("pdf reader page failed: %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 11. Admin deletes book
	resp = doJSON(t, "DELETE", ts.URL+"/api/books/"+strconvI(b1.ID), adminLogin.Token, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("admin delete failed: %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func strconvI(id int64) string {
	return json.Number(strings.TrimSpace(string(mustMarshal(id)))).String()
}

func mustMarshal(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
