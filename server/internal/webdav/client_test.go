package webdav

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type recorded struct {
	method string
	uri    string // raw request target as received on the wire
}

// recordingServer records raw request URIs and answers success for every method.
func recordingServer(t *testing.T) (*httptest.Server, func() []recorded) {
	t.Helper()
	var mu sync.Mutex
	var reqs []recorded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		reqs = append(reqs, recorded{r.Method, r.RequestURI})
		mu.Unlock()
		_, _ = io.Copy(io.Discard, r.Body)
		switch r.Method {
		case "PROPFIND":
			w.WriteHeader(http.StatusMultiStatus)
		case "GET":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		default:
			w.WriteHeader(http.StatusCreated)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func() []recorded {
		mu.Lock()
		defer mu.Unlock()
		return append([]recorded{}, reqs...)
	}
}

func TestResolveURLEncodesOnce(t *testing.T) {
	cases := []struct {
		name    string
		base    string
		baseDir string
		rel     string
		want    string
	}{
		{"raw chinese", "https://dav.example/远程挂载-nfs__10.0.0.128/WebDav/book", "/VoiletBook", "", "https://dav.example/%E8%BF%9C%E7%A8%8B%E6%8C%82%E8%BD%BD-nfs__10.0.0.128/WebDav/book/VoiletBook"},
		{"encoded chinese", "https://dav.example/%E8%BF%9C%E7%A8%8B%E6%8C%82%E8%BD%BD-nfs__10.0.0.128/WebDav/book", "/VoiletBook", "", "https://dav.example/%E8%BF%9C%E7%A8%8B%E6%8C%82%E8%BD%BD-nfs__10.0.0.128/WebDav/book/VoiletBook"},
		{"lowercase encoded chinese", "https://dav.example/%e8%bf%9c%e7%a8%8b/book/", "", "", "https://dav.example/%E8%BF%9C%E7%A8%8B/book"},
		{"raw space", "https://dav.example/my books", "", "a b.txt", "https://dav.example/my%20books/a%20b.txt"},
		{"encoded space", "https://dav.example/my%20books", "", "", "https://dav.example/my%20books"},
		{"raw hash", "https://dav.example/c#d/book", "", "", "https://dav.example/c%23d/book"},
		{"encoded hash", "https://dav.example/c%23d/book", "", "", "https://dav.example/c%23d/book"},
		{"raw question", "https://dav.example/q?r/book", "", "", "https://dav.example/q%3Fr/book"},
		{"encoded question", "https://dav.example/q%3Fr/book", "", "", "https://dav.example/q%3Fr/book"},
		{"stray percent", "https://dav.example/100%/book", "", "", "https://dav.example/100%25/book"},
		{"encoded percent", "https://dav.example/100%25/book", "", "", "https://dav.example/100%25/book"},
		{"literal percent followed by hex stays encoded", "https://dav.example/a%2520b", "", "", "https://dav.example/a%2520b"},
		{"encoded slash kept in segment", "https://dav.example/a%2Fb", "", "", "https://dav.example/a%2Fb"},
		{"encoded base dir chinese", "https://dav.example/dav", "/%E4%B9%A6%E6%9E%B6", "books/x.txt", "https://dav.example/dav/%E4%B9%A6%E6%9E%B6/books/x.txt"},
		{"raw base dir specials", "https://dav.example/dav", "/书架 #1?/", "", "https://dav.example/dav/%E4%B9%A6%E6%9E%B6%20%231%3F"},
		{"port and no path", "https://dav.example:8443", "", "", "https://dav.example:8443/"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := NewClient(tc.base, "u", "p", tc.baseDir)
			got, err := c.resolveURL(tc.rel)
			if err != nil {
				t.Fatalf("resolveURL: %v", err)
			}
			if got != tc.want {
				t.Fatalf("resolveURL = %q, want %q", got, tc.want)
			}
			if strings.Contains(got, "%25E8") || strings.Contains(got, "%2520") && !strings.Contains(tc.base, "%2520") {
				t.Fatalf("double encoding detected: %q", got)
			}
		})
	}
}

func TestRequestsSendPathEncodedOnce(t *testing.T) {
	for _, base := range []string{
		"/远程挂载-nfs/WebDav/book",
		"/%E8%BF%9C%E7%A8%8B%E6%8C%82%E8%BD%BD-nfs/WebDav/book",
	} {
		srv, reqs := recordingServer(t)
		c := NewClient(srv.URL+base, "u", "p", "/书架 #1")
		ctx := context.Background()
		if err := c.TestConnection(ctx); err != nil {
			t.Fatalf("%s: TestConnection: %v", base, err)
		}
		if err := c.Upload(ctx, "books/测试 #1?.txt", strings.NewReader("hi"), 2, "text/plain"); err != nil {
			t.Fatalf("%s: Upload: %v", base, err)
		}
		resp, err := c.Open(ctx, "books/测试 #1?.txt", "")
		if err != nil {
			t.Fatalf("%s: Open: %v", base, err)
		}
		resp.Body.Close()
		if err := c.Delete(ctx, "books/测试 #1?.txt"); err != nil {
			t.Fatalf("%s: Delete: %v", base, err)
		}
		wantPrefix := "/%E8%BF%9C%E7%A8%8B%E6%8C%82%E8%BD%BD-nfs/WebDav/book/%E4%B9%A6%E6%9E%B6%20%231"
		wantFile := wantPrefix + "/books/%E6%B5%8B%E8%AF%95%20%231%3F.txt"
		got := reqs()
		seen := map[string]bool{}
		for _, r := range got {
			seen[r.method+" "+r.uri] = true
			if strings.Contains(r.uri, "%25") {
				t.Errorf("%s: double-encoded request URI %s %s", base, r.method, r.uri)
			}
		}
		for _, w := range []string{
			"PROPFIND " + wantPrefix,
			"MKCOL " + wantPrefix + "/",
			"MKCOL " + wantPrefix + "/books/",
			"PUT " + wantFile,
			"GET " + wantFile,
			"DELETE " + wantFile,
		} {
			if !seen[w] {
				t.Errorf("%s: missing request %q; got %v", base, w, got)
			}
		}
	}
}

func TestEnsureBaseDirNestedSpecialSegments(t *testing.T) {
	srv, reqs := recordingServer(t)
	c := NewClient(srv.URL+"/远程", "u", "p", "/a%2Fb/c d/%23e")
	if err := c.EnsureBaseDir(context.Background()); err != nil {
		t.Fatal(err)
	}
	var mkcols []string
	for _, r := range reqs() {
		if r.method == "MKCOL" {
			mkcols = append(mkcols, r.uri)
		}
	}
	// Only the configured base dir segments are created, not the URL path itself.
	expected := []string{
		"/%E8%BF%9C%E7%A8%8B/a%2Fb/",
		"/%E8%BF%9C%E7%A8%8B/a%2Fb/c%20d/",
		"/%E8%BF%9C%E7%A8%8B/a%2Fb/c%20d/%23e/",
	}
	if strings.Join(mkcols, ",") != strings.Join(expected, ",") {
		t.Fatalf("MKCOL URIs = %v, want %v", mkcols, expected)
	}
}
