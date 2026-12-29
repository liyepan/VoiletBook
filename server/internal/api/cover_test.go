package api_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/db"
)

func coverTestEPUB(t *testing.T, mode string, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 800, 1200))
	for y := 0; y < 1200; y++ {
		for x := 0; x < 800; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var pic bytes.Buffer
	if err := png.Encode(&pic, img); err != nil {
		t.Fatal(err)
	}
	meta, prop := "", ""
	body := "<p>" + strings.Repeat("This is a text chapter without a cover. ", 5) + "</p>"
	switch mode {
	case "epub3":
		prop = ` properties="cover-image"`
	case "epub2":
		meta = `<meta name="cover" content="pic"/>`
	case "svg":
		body = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 800 1200"><image width="800" height="1200" xlink:href="../Images/picture.png"/></svg>`
	case "img":
		body = `<img src="../Images/picture.png"/>`
	}
	item := ""
	if mode != "none" {
		item = `<item id="pic" href="../Images/picture.png" media-type="image/png"` + prop + "/>"
	}
	// Keep all content under OEBPS by using a manifest image path relative to OEBPS.
	item = strings.ReplaceAll(item, "../Images/", "Images/")
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	add := func(name string, data []byte) {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	add("mimetype", []byte("application/epub+zip"))
	add("META-INF/container.xml", []byte(`<container><rootfiles><rootfile full-path="OEBPS/content.opf"/></rootfiles></container>`))
	add("OEBPS/content.opf", []byte(`<package version="3.0"><metadata>`+meta+`</metadata><manifest><item id="c" href="Text/first.xhtml" media-type="application/xhtml+xml"/>`+item+`</manifest><spine><itemref idref="c"/></spine></package>`))
	add("OEBPS/Text/first.xhtml", []byte("<html><body>"+body+"</body></html>"))
	if mode != "none" {
		add("OEBPS/Images/picture.png", pic.Bytes())
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func coverTestPDF() []byte {
	first := "0.8 0.1 0.1 rg 0 0 300 400 re f"
	second := "0.1 0.1 0.8 rg 0 0 300 400 re f"
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Contents 5 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Contents 6 0 R >>",
		fmt.Sprintf(`<< /Length %d >>
stream
%s
endstream`, len(first), first),
		fmt.Sprintf(`<< /Length %d >>
stream
%s
endstream`, len(second), second),
	}
	var b bytes.Buffer
	b.WriteString(`%PDF-1.4
`)
	offsets := []int{}
	for i, o := range objs {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, `%d 0 obj
%s
endobj
`, i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, `xref
0 %d
0000000000 65535 f
`, len(objs)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, `%010d 00000 n
`, o)
	}
	fmt.Fprintf(&b, `trailer
<< /Size %d /Root 1 0 R >>
startxref
%d
%%EOF
`, len(objs)+1, xref)
	return b.Bytes()
}

func TestBookCoversV060(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm not installed")
	}
	ts, store := setupReaderTestServer(t)
	wd := newMockWebDAV(t, "davuser", "davpass")
	defer wd.Close()
	tok := loginAs(t, ts.URL, "rootadmin", "supersecret99")
	resp := doJSON(t, "PUT", ts.URL+"/api/settings/webdav", tok, map[string]string{
		"url": wd.URL, "username": "davuser", "password": "davpass", "base_dir": "/VoiletBook",
	})
	resp.Body.Close()

	red := color.RGBA{200, 25, 25, 255}
	type fixture struct {
		name  string
		id    int64
		cover bool
	}
	var fixtures []fixture
	add := func(name string, data []byte, cover bool) int64 {
		id := uploadFile(t, ts.URL, tok, name, name, data)
		fixtures = append(fixtures, fixture{name, id, cover})
		return id
	}
	pdfID := add("first.pdf", coverTestPDF(), true)
	for _, mode := range []string{"epub3", "epub2", "svg", "img", "none"} {
		add(mode+".epub", coverTestEPUB(t, mode, red), mode != "none")
	}
	add("text.txt", []byte("plain text"), false)
	add("text.md", []byte("# Markdown"), false)

	waitReady := func() {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for _, f := range fixtures {
			for {
				rec, err := store.GetIndex(f.id)
				if err == nil && rec.Status == "ready" {
					break
				}
				if err == nil && rec.Status == "failed" {
					t.Fatalf("%s indexing failed: %s", f.name, rec.Error)
				}
				if time.Now().After(deadline) {
					t.Fatalf("timeout waiting for %s", f.name)
				}
				time.Sleep(30 * time.Millisecond)
			}
		}
	}
	waitReady()

	list := func() map[int64]db.Book {
		t.Helper()
		r := doJSON(t, "GET", ts.URL+"/api/books", tok, nil)
		defer r.Body.Close()
		var books []db.Book
		if err := json.NewDecoder(r.Body).Decode(&books); err != nil {
			t.Fatal(err)
		}
		out := map[int64]db.Book{}
		for _, b := range books {
			out[b.ID] = b
		}
		return out
	}
	get := func(u string) (*http.Response, []byte) {
		t.Helper()
		r, err := http.Get(u)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r, b
	}
	authURL := func(u string) string {
		sep := "?"
		if strings.Contains(u, "?") {
			sep = "&"
		}
		return ts.URL + u + sep + "token=" + url.QueryEscape(tok)
	}
	index := filepath.Join(os.Getenv("DB_DIR"), "index")

	check := func() map[int64]db.Book {
		t.Helper()
		books := list()
		for _, f := range fixtures {
			b := books[f.id]
			p := filepath.Join(index, strconv.FormatInt(f.id, 10), "cover.jpg")
			if !f.cover {
				if b.CoverURL != "" {
					t.Errorf("%s unexpectedly has cover %s", f.name, b.CoverURL)
				}
				if _, err := os.Stat(p); !os.IsNotExist(err) {
					t.Errorf("%s unexpectedly stored a cover: %v", f.name, err)
				}
				r, _ := get(authURL(fmt.Sprintf("/api/books/%d/cover", f.id)))
				if r.StatusCode != 404 {
					t.Errorf("%s cover status = %d, want 404", f.name, r.StatusCode)
				}
				continue
			}
			if !strings.Contains(b.CoverURL, "?v=") {
				t.Fatalf("%s missing versioned cover URL: %q", f.name, b.CoverURL)
			}
			r, data := get(authURL(b.CoverURL))
			if r.StatusCode != 200 {
				t.Fatalf("%s cover status = %d", f.name, r.StatusCode)
			}
			if ct := r.Header.Get("Content-Type"); ct != "image/jpeg" {
				t.Errorf("%s content type = %s", f.name, ct)
			}
			if cc := r.Header.Get("Cache-Control"); !strings.Contains(cc, "no-cache") {
				t.Errorf("%s cache control = %s", f.name, cc)
			}
			img, err := jpeg.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds().Dx() != 500 {
				t.Errorf("%s width = %d, want 500", f.name, img.Bounds().Dx())
			}
			cr, cg, cb, _ := img.At(10, 10).RGBA()
			if cr>>8 < 150 || cg>>8 > 100 || cb>>8 > 100 {
				t.Errorf("%s wrong cover color: %d %d %d", f.name, cr>>8, cg>>8, cb>>8)
			}
			req, _ := http.NewRequest("GET", authURL(b.CoverURL), nil)
			req.Header.Set("If-None-Match", r.Header.Get("ETag"))
			cond, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			cond.Body.Close()
			if cond.StatusCode != http.StatusNotModified {
				t.Errorf("%s conditional request = %d", f.name, cond.StatusCode)
			}
		}
		return books
	}
	before := check()
	r, _ := get(ts.URL + before[pdfID].CoverURL)
	if r.StatusCode != 401 {
		t.Errorf("unauthenticated cover status = %d, want 401", r.StatusCode)
	}

	// Simulate a book indexed before this release.
	if err := os.Remove(filepath.Join(index, strconv.FormatInt(pdfID, 10), "cover.jpg")); err != nil {
		t.Fatal(err)
	}
	if got := list()[pdfID].CoverURL; got != "" {
		t.Errorf("book without stored cover should fall back, got %s", got)
	}
	time.Sleep(10 * time.Millisecond)
	rb := doJSON(t, "POST", ts.URL+"/api/settings/index/rebuild", tok, nil)
	if rb.StatusCode != 200 {
		t.Fatalf("rebuild status = %d", rb.StatusCode)
	}
	rb.Body.Close()
	deadline := time.Now().Add(20 * time.Second)
	for {
		st := doJSON(t, "GET", ts.URL+"/api/settings/index", tok, nil)
		var out struct {
			Rebuild struct {
				Running bool `json:"running"`
				Failed  int  `json:"failed"`
			} `json:"rebuild"`
		}
		_ = json.NewDecoder(st.Body).Decode(&out)
		st.Body.Close()
		if out.Rebuild.Failed > 0 {
			t.Fatalf("rebuild failed: %d", out.Rebuild.Failed)
		}
		if !out.Rebuild.Running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("rebuild timeout")
		}
		time.Sleep(30 * time.Millisecond)
	}
	after := check()
	for _, f := range fixtures {
		if f.cover && before[f.id].CoverURL == after[f.id].CoverURL {
			t.Errorf("%s cover URL did not change after rebuild", f.name)
		}
	}

	del := doJSON(t, "DELETE", fmt.Sprintf("%s/api/books/%d", ts.URL, pdfID), tok, nil)
	del.Body.Close()
	if del.StatusCode != 200 {
		t.Fatalf("delete status = %d", del.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(index, strconv.FormatInt(pdfID, 10))); !os.IsNotExist(err) {
		t.Errorf("deleted book index still exists: %v", err)
	}
	r, _ = get(authURL(after[pdfID].CoverURL))
	if r.StatusCode != 404 {
		t.Errorf("deleted cover status = %d, want 404", r.StatusCode)
	}
}
