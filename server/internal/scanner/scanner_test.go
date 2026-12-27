package scanner

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/db"
)

type node struct {
	dir   bool
	size  int64
	mtime string
	etag  string
}

type fakeDAV struct {
	mu     sync.Mutex
	files  map[string]*node
	status int
	badXML bool
}

func newFakeDAV() *fakeDAV {
	f := &fakeDAV{files: map[string]*node{}}
	f.files["/"] = &node{dir: true}
	return f
}

func (f *fakeDAV) mkdir(p string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for p != "/" && p != "." {
		f.files[p] = &node{dir: true}
		p = path.Dir(p)
	}
}

func (f *fakeDAV) put(p string, size int64, etag string) {
	f.mkdir(path.Dir(p))
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[p] = &node{size: size, mtime: fmt.Sprintf("Wed, 21 Oct 2026 07:28:%02d GMT", size%60), etag: etag}
}

func (f *fakeDAV) remove(p string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.files, p)
}

func xmlEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func (f *fakeDAV) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Method != "PROPFIND" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	if f.badXML {
		w.WriteHeader(207)
		_, _ = w.Write([]byte("<d:multistatus><d:response>"))
		return
	}
	p := strings.TrimRight(r.URL.Path, "/")
	if p == "" {
		p = "/"
	}
	self, ok := f.files[p]
	if !ok || !self.dir {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:">`)
	write := func(name string, n *node) {
		href := name
		if n.dir && !strings.HasSuffix(href, "/") {
			href += "/"
		}
		segs := strings.Split(href, "/")
		for i, s := range segs {
			segs[i] = url.PathEscape(s)
		}
		fmt.Fprintf(&b, "<d:response><d:href>%s</d:href><d:propstat><d:prop>", strings.Join(segs, "/"))
		if n.dir {
			b.WriteString("<d:resourcetype><d:collection/></d:resourcetype>")
		} else {
			fmt.Fprintf(&b, "<d:resourcetype/><d:getcontentlength>%d</d:getcontentlength><d:getlastmodified>%s</d:getlastmodified><d:getetag>%s</d:getetag>", n.size, n.mtime, xmlEscape(n.etag))
		}
		b.WriteString("</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>")
	}
	write(p, self)
	for name, n := range f.files {
		if name != p && path.Dir(name) == p {
			write(name, n)
		}
	}
	b.WriteString("</d:multistatus>")
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(207)
	_, _ = w.Write([]byte(b.String()))
}

func setup(t *testing.T) (*db.Store, *fakeDAV, *Scanner) {
	t.Helper()
	store, err := db.Open(t.TempDir(), "test-secret-test-secret-test-secret")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	dav := newFakeDAV()
	srv := httptest.NewServer(dav)
	t.Cleanup(srv.Close)
	dav.mkdir("/远程 挂载/book")
	if _, err := store.SaveWebDAVConfig(srv.URL+"/远程 挂载/book", "u", "p", "/"); err != nil {
		t.Fatal(err)
	}
	return store, dav, New(store, time.Minute)
}

func booksByPath(t *testing.T, s *db.Store) map[string]db.IndexedBook {
	t.Helper()
	list, err := s.ListIndexedBooks()
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]db.IndexedBook{}
	for _, b := range list {
		m[b.WebDAVPath] = b
	}
	return m
}

func TestScanAddChangeRemove(t *testing.T) {
	store, dav, sc := setup(t)
	root := "/远程 挂载/book"
	dav.put(root+"/三体.epub", 100, `"e1"`)
	dav.put(root+"/科幻/沙丘.txt", 50, `"t1"`)
	dav.put(root+"/notes.pdf", 10, `"p1"`)
	dav.put(root+"/cover.jpg", 10, `"j1"`)
	ctx := context.Background()

	res, err := sc.ScanOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 3 {
		t.Fatalf("added = %d, want 3 (%+v)", res.Added, res)
	}
	books, _ := store.ListBooks(db.BookFilter{})
	titles := map[string]bool{}
	for _, b := range books {
		titles[b.Title] = true
	}
	for _, want := range []string{"三体", "沙丘", "notes"} {
		if !titles[want] {
			t.Errorf("missing scanned title %q, got %v", want, titles)
		}
	}
	if titles["cover"] {
		t.Errorf("unsupported file was indexed")
	}

	res, err = sc.ScanOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Changed || res.Added+res.Updated+res.Removed != 0 {
		t.Fatalf("unchanged scan modified index: %+v", res)
	}

	dav.put(root+"/三体.epub", 120, `"e2"`)
	res, err = sc.ScanOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 1 || res.Added != 0 || res.Removed != 0 {
		t.Fatalf("change scan = %+v, want 1 updated", res)
	}
	if b := booksByPath(t, store)["三体.epub"]; b.FileSize != 120 {
		t.Fatalf("size after change = %d, want 120", b.FileSize)
	}

	dav.remove(root + "/notes.pdf")
	time.Sleep(1100 * time.Millisecond) // created_at has second precision
	res, err = sc.ScanOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Removed != 1 {
		t.Fatalf("remove scan = %+v, want 1 removed", res)
	}
	if _, ok := booksByPath(t, store)["notes.pdf"]; ok {
		t.Fatal("removed file still indexed")
	}
}

func TestScanDoesNotDuplicateUploadedBooks(t *testing.T) {
	store, dav, sc := setup(t)
	root := "/远程 挂载/book"
	up, err := store.CreateBook("我的自定义书名", "作者", "txt", 42, "books/0123456789abcdef.txt", nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	dav.put(root+"/books/0123456789abcdef.txt", 42, `"u1"`)
	time.Sleep(1100 * time.Millisecond)
	for i := 0; i < 2; i++ {
		if _, err := sc.ScanOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	idx := booksByPath(t, store)
	if len(idx) != 1 {
		t.Fatalf("expected 1 book, got %d: %v", len(idx), idx)
	}
	got, err := store.GetBookByID(up.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "我的自定义书名" || got.Author != "作者" {
		t.Fatalf("uploaded book metadata changed: %+v", got)
	}
}

func TestFailedScanLeavesIndexIntact(t *testing.T) {
	store, dav, sc := setup(t)
	root := "/远程 挂载/book"
	dav.put(root+"/a.txt", 1, `"a"`)
	dav.put(root+"/sub/b.epub", 2, `"b"`)
	if _, err := sc.ScanOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	before := booksByPath(t, store)
	if len(before) != 2 {
		t.Fatalf("setup indexed %d", len(before))
	}
	for _, tc := range []struct {
		name   string
		status int
		bad    bool
	}{
		{"auth", 401, false},
		{"forbidden", 403, false},
		{"notfound", 404, false},
		{"server error", 500, false},
		{"malformed", 0, true},
	} {
		dav.mu.Lock()
		dav.status, dav.badXML = tc.status, tc.bad
		dav.mu.Unlock()
		if _, err := sc.ScanOnce(context.Background()); err == nil {
			t.Errorf("%s: expected error", tc.name)
		}
		if after := booksByPath(t, store); len(after) != len(before) {
			t.Errorf("%s: index changed from %d to %d books", tc.name, len(before), len(after))
		}
	}
	dav.mu.Lock()
	dav.status, dav.badXML = 0, false
	dav.mu.Unlock()
	srvFail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/sub") {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		dav.ServeHTTP(w, r)
	}))
	defer srvFail.Close()
	if _, err := store.SaveWebDAVConfig(srvFail.URL+"/远程 挂载/book", "u", "p", "/"); err != nil {
		t.Fatal(err)
	}
	if _, err := sc.ScanOnce(context.Background()); err == nil {
		t.Fatal("partial failure: expected error")
	}
	if after := booksByPath(t, store); len(after) != len(before) {
		t.Fatalf("partial failure changed index: %d -> %d", len(before), len(after))
	}

	srvFail.Close()
	if _, err := sc.ScanOnce(context.Background()); err == nil {
		t.Fatal("network error: expected error")
	}
	if after := booksByPath(t, store); len(after) != len(before) {
		t.Fatalf("network error changed index")
	}
}
