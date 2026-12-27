package api

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"sync"
)

type staticEntry struct {
	data []byte
	gz   []byte
	etag string
}

var (
	staticMu    sync.RWMutex
	staticCache = map[string]*staticEntry{}
)

func compressible(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".html", ".js", ".mjs", ".css", ".svg", ".json", ".txt", ".xml", ".map":
		return true
	}
	return false
}

func (s *Server) loadStatic(p string) (*staticEntry, bool) {
	staticMu.RLock()
	e, ok := staticCache[p]
	staticMu.RUnlock()
	if ok {
		return e, true
	}
	data, err := fs.ReadFile(s.WebFS, p)
	if err != nil {
		return nil, false
	}
	sum := sha256.Sum256(data)
	e = &staticEntry{data: data, etag: "\"" + hex.EncodeToString(sum[:12]) + "\""}
	if compressible(p) {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		_, _ = zw.Write(data)
		_ = zw.Close()
		if buf.Len() < len(data) {
			e.gz = buf.Bytes()
		}
	}
	staticMu.Lock()
	staticCache[p] = e
	staticMu.Unlock()
	return e, true
}

func cacheControlFor(p string) string {
	switch {
	case strings.HasPrefix(p, "assets/"):
		// Vite emits content-hashed filenames.
		return "public, max-age=31536000, immutable"
	case p == "index.html":
		return "no-cache"
	case strings.HasPrefix(p, "reader/vendor/"):
		return "public, max-age=604800"
	default:
		return "no-cache"
	}
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if s.WebFS == nil {
		http.NotFound(w, r)
		return
	}
	cleanPath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if cleanPath == "" || cleanPath == "." {
		cleanPath = "index.html"
	}
	entry, ok := s.loadStatic(cleanPath)
	if !ok {
		// SPA fallback to index.html for non-asset routes
		if strings.Contains(path.Base(cleanPath), ".") || strings.HasPrefix(cleanPath, "api/") {
			http.NotFound(w, r)
			return
		}
		cleanPath = "index.html"
		entry, ok = s.loadStatic(cleanPath)
		if !ok {
			http.NotFound(w, r)
			return
		}
	}

	if ct := mime.TypeByExtension(filepath.Ext(cleanPath)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if strings.HasSuffix(cleanPath, ".svg") {
		w.Header().Set("Content-Type", "image/svg+xml")
	}
	w.Header().Set("Cache-Control", cacheControlFor(cleanPath))
	w.Header().Set("X-Content-Type-Options", "nosniff")

	etag := entry.etag
	body := entry.data
	useGz := entry.gz != nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")
	if entry.gz != nil {
		w.Header().Add("Vary", "Accept-Encoding")
	}
	if useGz {
		body = entry.gz
		etag = strings.TrimSuffix(entry.etag, "\"") + "-gz\""
		w.Header().Set("Content-Encoding", "gzip")
	}
	w.Header().Set("ETag", etag)
	if match := r.Header.Get("If-None-Match"); match != "" {
		for _, m := range strings.Split(match, ",") {
			if strings.TrimSpace(m) == etag || strings.TrimSpace(m) == entry.etag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
	}
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = w.Write(body)
}

var _ = io.Discard
