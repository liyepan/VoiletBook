package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"testing"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/api"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/config"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/db"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/indexer"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/pdfpages"
)

func setupReaderTestServer(t *testing.T) (*httptest.Server, *db.Store) {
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
	srv.PDF = pdfpages.New(filepath.Join(cfg.DBDir, "cache", "pdf"), 0, 2)
	srv.Index = indexer.New(store, filepath.Join(cfg.DBDir, "index"), srv.PDF, srv.FetchBookFile)
	srv.Index.Start()
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, store
}

func loginAs(t *testing.T, baseURL, identifier, password string) string {
	t.Helper()
	resp := doJSON(t, "POST", baseURL+"/api/auth/login", "", map[string]string{
		"identifier": identifier,
		"password":   password,
	})
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("login %s failed (%d): %s", identifier, resp.StatusCode, string(b))
	}
	var out struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out.Token
}

func uploadFile(t *testing.T, baseURL, token, filename, title string, content []byte) int64 {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("title", title)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(content)
	_ = mw.Close()

	req, err := http.NewRequest("POST", baseURL+"/api/books/upload", &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 201 && resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("upload %s failed (%d): %s", filename, resp.StatusCode, string(b))
	}
	var out struct {
		ID int64 `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out.ID
}

func buildMinimalPDF() []byte {
	var objs []string
	objs = append(objs, "<< /Type /Catalog /Pages 2 0 R /Outlines 8 0 R >>")
	objs = append(objs, "<< /Type /Pages /Kids [3 0 R 4 0 R 5 0 R] /Count 3 >>")
	objs = append(objs, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 6 0 R >> >> /Contents 7 0 R >>")
	objs = append(objs, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 6 0 R >> >> /Contents 7 0 R >>")
	objs = append(objs, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Resources << /Font << /F1 6 0 R >> >> /Contents 7 0 R >>")
	objs = append(objs, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	stream := "BT /F1 18 Tf 40 300 Td (VoiletBook PDF Page) Tj ET"
	objs = append(objs, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))
	objs = append(objs, "<< /Type /Outlines /First 9 0 R /Last 10 0 R /Count 3 >>")
	objs = append(objs, "<< /Title (Chapter 1) /Parent 8 0 R /Next 10 0 R /Dest [3 0 R /Fit] >>")
	objs = append(objs, "<< /Title (Chapter 2) /Parent 8 0 R /Prev 9 0 R /First 11 0 R /Last 11 0 R /Count 1 /Dest [4 0 R /Fit] >>")
	objs = append(objs, "<< /Title (Section 2.1) /Parent 10 0 R /Dest [5 0 R /Fit] >>")

	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objs)+1)
	for i, body := range objs {
		offsets[i+1] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for i := 1; i <= len(objs); i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xrefPos)
	return buf.Bytes()
}

func TestPerUserProgressIsolation(t *testing.T) {
	ts, _ := setupReaderTestServer(t)
	wd := newMockWebDAV(t, "davuser", "davpass")
	defer wd.Close()

	adminTok := loginAs(t, ts.URL, "rootadmin", "supersecret99")
	resp := doJSON(t, "PUT", ts.URL+"/api/settings/webdav", adminTok, map[string]string{
		"url": wd.URL, "username": "davuser", "password": "davpass", "base_dir": "/VoiletBook",
	})
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("save webdav: %d", resp.StatusCode)
	}

	resp = doJSON(t, "POST", ts.URL+"/api/admin/users", adminTok, map[string]string{
		"username": "alice", "email": "alice@example.com", "password": "alicepass123", "nickname": "Alice", "role": "user",
	})
	resp.Body.Close()
	if resp.StatusCode != 201 {
		t.Fatalf("create user alice: %d", resp.StatusCode)
	}
	aliceTok := loginAs(t, ts.URL, "alice@example.com", "alicepass123")

	txt := []byte("第一章 开始\n\n这是一段正文。\n\n第二章 继续\n\n这是另一段正文。\n")
	bookID := uploadFile(t, ts.URL, adminTok, "story.txt", "测试故事", txt)

	r1 := doJSON(t, "PUT", fmt.Sprintf("%s/api/books/%d/progress", ts.URL, bookID), adminTok, map[string]any{
		"location": "c:120", "progress": 0.75,
	})
	r1.Body.Close()
	if r1.StatusCode != 200 {
		t.Fatalf("admin save progress: %d", r1.StatusCode)
	}
	r2 := doJSON(t, "PUT", fmt.Sprintf("%s/api/books/%d/progress", ts.URL, bookID), aliceTok, map[string]any{
		"location": "c:20", "progress": 0.25,
	})
	r2.Body.Close()
	if r2.StatusCode != 200 {
		t.Fatalf("alice save progress: %d", r2.StatusCode)
	}

	checkManifest := func(tok, wantLoc string, wantProg float64) {
		t.Helper()
		resp := doJSON(t, "GET", fmt.Sprintf("%s/api/reader/%d", ts.URL, bookID), tok, nil)
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("manifest status %d", resp.StatusCode)
		}
		var m struct {
			Location string  `json:"location"`
			Progress float64 `json:"progress"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&m)
		if m.Location != wantLoc || m.Progress != wantProg {
			t.Fatalf("got (%q, %.2f), want (%q, %.2f)", m.Location, m.Progress, wantLoc, wantProg)
		}
	}
	checkManifest(adminTok, "c:120", 0.75)
	checkManifest(aliceTok, "c:20", 0.25)

	unauth := doJSON(t, "GET", fmt.Sprintf("%s/api/reader/%d", ts.URL, bookID), "", nil)
	unauth.Body.Close()
	if unauth.StatusCode != 401 {
		t.Fatalf("expected 401 unauth reader, got %d", unauth.StatusCode)
	}
}

func TestPDFPageServingAndTOC(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm not installed")
	}
	ts, _ := setupReaderTestServer(t)
	wd := newMockWebDAV(t, "davuser", "davpass")
	defer wd.Close()

	adminTok := loginAs(t, ts.URL, "rootadmin", "supersecret99")
	resp := doJSON(t, "PUT", ts.URL+"/api/settings/webdav", adminTok, map[string]string{
		"url": wd.URL, "username": "davuser", "password": "davpass", "base_dir": "/VoiletBook",
	})
	resp.Body.Close()

	bookID := uploadFile(t, ts.URL, adminTok, "sample.pdf", "Sample PDF", buildMinimalPDF())

	mResp := doJSON(t, "GET", fmt.Sprintf("%s/api/reader/%d", ts.URL, bookID), adminTok, nil)
	defer mResp.Body.Close()
	if mResp.StatusCode != 200 {
		b, _ := io.ReadAll(mResp.Body)
		t.Fatalf("pdf manifest failed (%d): %s", mResp.StatusCode, string(b))
	}
	var manifest struct {
		Pages int `json:"pages"`
		TOC   []struct {
			Title string `json:"title"`
			Page  int    `json:"page"`
			Level int    `json:"level"`
		} `json:"toc"`
	}
	_ = json.NewDecoder(mResp.Body).Decode(&manifest)
	if manifest.Pages != 3 {
		t.Fatalf("expected 3 pages, got %d", manifest.Pages)
	}
	if len(manifest.TOC) != 3 {
		t.Fatalf("expected 3 TOC entries, got %+v", manifest.TOC)
	}
	if manifest.TOC[0].Title != "Chapter 1" || manifest.TOC[0].Page != 1 || manifest.TOC[0].Level != 0 {
		t.Fatalf("unexpected TOC[0]: %+v", manifest.TOC[0])
	}
	if manifest.TOC[1].Title != "Chapter 2" || manifest.TOC[1].Page != 2 || manifest.TOC[1].Level != 0 {
		t.Fatalf("unexpected TOC[1]: %+v", manifest.TOC[1])
	}
	if manifest.TOC[2].Title != "Section 2.1" || manifest.TOC[2].Page != 3 || manifest.TOC[2].Level != 1 {
		t.Fatalf("unexpected TOC[2]: %+v", manifest.TOC[2])
	}

	pResp := doJSON(t, "GET", fmt.Sprintf("%s/api/reader/%d/pdf/page/2?w=1000", ts.URL, bookID), adminTok, nil)
	defer pResp.Body.Close()
	if pResp.StatusCode != 200 {
		b, _ := io.ReadAll(pResp.Body)
		t.Fatalf("pdf page 2 failed (%d): %s", pResp.StatusCode, string(b))
	}
	if ct := pResp.Header.Get("Content-Type"); ct != "image/jpeg" {
		t.Fatalf("expected image/jpeg, got %q", ct)
	}
	img, _ := io.ReadAll(pResp.Body)
	if len(img) < 200 || img[0] != 0xff || img[1] != 0xd8 {
		t.Fatalf("expected JPEG bytes, got len=%d", len(img))
	}

	bad := doJSON(t, "GET", fmt.Sprintf("%s/api/reader/%d/pdf/page/99?w=1000", ts.URL, bookID), adminTok, nil)
	bad.Body.Close()
	if bad.StatusCode != 404 {
		t.Fatalf("expected 404 for page 99, got %d", bad.StatusCode)
	}

	unauth := doJSON(t, "GET", fmt.Sprintf("%s/api/reader/%d/pdf/page/1?w=1000", ts.URL, bookID), "", nil)
	unauth.Body.Close()
	if unauth.StatusCode != 401 {
		t.Fatalf("expected 401 for unauth pdf page, got %d", unauth.StatusCode)
	}
}
