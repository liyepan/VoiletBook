package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/booktext"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/db"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/pdfpages"
)

// readerBook loads a book for an authenticated reader request.
func (s *Server) readerBook(w http.ResponseWriter, r *http.Request) (*db.User, *db.Book, bool) {
	u, ok := s.requireAuth(w, r)
	if !ok {
		return nil, nil, false
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的书籍 ID")
		return nil, nil, false
	}
	book, err := s.Store.GetBookByID(id, u.ID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "书籍不存在")
		return nil, nil, false
	}
	return u, book, true
}

func (s *Server) fingerprint(book *db.Book) string {
	fp, err := s.Store.BookFingerprint(book.ID)
	if err != nil {
		fp = fmt.Sprintf("%d", book.FileSize)
	}
	return fp
}

// downloadToFile copies a book from WebDAV to a local file.
func (s *Server) downloadToFile(r *http.Request, book *db.Book, dst string) error {
	client, err := s.getWebDAVClient()
	if err != nil {
		return err
	}
	// Independent of the browser request so a disconnect does not abort it.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	resp, err := client.Open(ctx, book.WebDAVPath, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(dst)
		return err
	}
	return f.Close()
}

type textDoc struct {
	fp       string
	text     string
	runes    []rune
	encoding string
	chapters []booktext.Chapter
	detected bool
}

var textCache = struct {
	sync.Mutex
	m map[int64]*textDoc
}{m: map[int64]*textDoc{}}

func (s *Server) loadText(r *http.Request, book *db.Book) (*textDoc, error) {
	fp := s.fingerprint(book)
	textCache.Lock()
	if d, ok := textCache.m[book.ID]; ok && d.fp == fp {
		textCache.Unlock()
		return d, nil
	}
	textCache.Unlock()

	client, err := s.getWebDAVClient()
	if err != nil {
		return nil, err
	}
	resp, err := client.Open(r.Context(), book.WebDAVPath, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 200<<20))
	if err != nil {
		return nil, err
	}
	text, enc := booktext.Decode(raw)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	d := &textDoc{fp: fp, text: text, runes: []rune(text), encoding: enc}
	if book.Format == "md" {
		d.chapters = booktext.ParseMarkdownHeadings(text)
		d.detected = len(d.chapters) > 0
		if len(d.chapters) == 0 {
			d.chapters, _ = booktext.ParseTXTChapters(text)
		}
	} else {
		d.chapters, d.detected = booktext.ParseTXTChapters(text)
	}
	textCache.Lock()
	if len(textCache.m) > 16 {
		textCache.m = map[int64]*textDoc{}
	}
	textCache.m[book.ID] = d
	textCache.Unlock()
	return d, nil
}

type epubDoc struct {
	fp string
	e  *booktext.Epub
	mu sync.Mutex
}

var epubCache = struct {
	sync.Mutex
	m map[int64]*epubDoc
}{m: map[int64]*epubDoc{}}

func (s *Server) loadEpub(r *http.Request, book *db.Book) (*epubDoc, error) {
	fp := s.fingerprint(book)
	epubCache.Lock()
	if d, ok := epubCache.m[book.ID]; ok && d.fp == fp {
		epubCache.Unlock()
		return d, nil
	}
	epubCache.Unlock()
	dir := filepath.Join(s.Cfg.DBDir, "cache", "epub")
	path := filepath.Join(dir, fmt.Sprintf("%d-%x.epub", book.ID, fnv(fp)))
	if _, err := os.Stat(path); err != nil {
		if err := s.downloadToFile(r, book, path); err != nil {
			return nil, err
		}
		// remove older versions
		if entries, err := os.ReadDir(dir); err == nil {
			prefix := fmt.Sprintf("%d-", book.ID)
			for _, en := range entries {
				if strings.HasPrefix(en.Name(), prefix) && filepath.Join(dir, en.Name()) != path {
					os.Remove(filepath.Join(dir, en.Name()))
				}
			}
		}
	}
	e, err := booktext.OpenEpub(path)
	if err != nil {
		os.Remove(path)
		return nil, err
	}
	d := &epubDoc{fp: fp, e: e}
	epubCache.Lock()
	if old, ok := epubCache.m[book.ID]; ok {
		old.e.Close()
	}
	epubCache.m[book.ID] = d
	epubCache.Unlock()
	return d, nil
}

func fnv(s string) uint64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}

// GET /api/reader/{id}
func (s *Server) handleReaderManifest(w http.ResponseWriter, r *http.Request) {
	u, book, ok := s.readerBook(w, r)
	if !ok {
		return
	}
	out := map[string]any{
		"id":       book.ID,
		"title":    book.Title,
		"author":   book.Author,
		"format":   book.Format,
		"location": book.Location,
		"progress": book.Progress,
		"user_id":  u.ID,
	}
	switch book.Format {
	case "pdf":
		if s.PDF == nil {
			writeErr(w, http.StatusServiceUnavailable, "PDF 渲染组件不可用")
			return
		}
		doc, err := s.PDF.Ensure(r.Context(), book.ID, s.fingerprint(book), func(dst string) error {
			return s.downloadToFile(r, book, dst)
		})
		if err != nil {
			writeErr(w, http.StatusBadGateway, "打开 PDF 失败: "+err.Error())
			return
		}
		out["pages"] = doc.Pages
		out["page_width"] = doc.Width
		out["page_height"] = doc.Height
		if doc.TOC == nil {
			out["toc"] = []pdfpages.TOCItem{}
		} else {
			out["toc"] = doc.TOC
		}
	case "txt", "md":
		d, err := s.loadText(r, book)
		if err != nil {
			writeErr(w, http.StatusBadGateway, "读取文本失败: "+err.Error())
			return
		}
		out["total_chars"] = len(d.runes)
		out["encoding"] = d.encoding
		out["toc"] = d.chapters
		out["toc_detected"] = d.detected
	case "epub":
		d, err := s.loadEpub(r, book)
		if err != nil {
			writeErr(w, http.StatusBadGateway, "打开 EPUB 失败: "+err.Error())
			return
		}
		d.mu.Lock()
		out["chapters"] = d.e.Chapters
		out["toc"] = d.e.TOC
		d.mu.Unlock()
	default:
		out["toc"] = []any{}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

type pdfTOC = struct {
	Title string `json:"title"`
	Page  int    `json:"page"`
	Level int    `json:"level"`
}

// GET /api/reader/{id}/text?start=&end=  (rune offsets)
func (s *Server) handleReaderText(w http.ResponseWriter, r *http.Request) {
	_, book, ok := s.readerBook(w, r)
	if !ok {
		return
	}
	if book.Format != "txt" && book.Format != "md" {
		writeErr(w, http.StatusBadRequest, "该书籍不是文本格式")
		return
	}
	d, err := s.loadText(r, book)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "读取文本失败: "+err.Error())
		return
	}
	start, _ := strconv.Atoi(r.URL.Query().Get("start"))
	end := len(d.runes)
	if v := r.URL.Query().Get("end"); v != "" {
		end, _ = strconv.Atoi(v)
	}
	if start < 0 {
		start = 0
	}
	if start > len(d.runes) {
		start = len(d.runes)
	}
	if end > len(d.runes) {
		end = len(d.runes)
	}
	if end < start {
		end = start
	}
	// Cap a single chunk to keep responses small.
	if end-start > 400000 {
		end = start + 400000
	}
	writeJSON(w, http.StatusOK, map[string]any{"start": start, "end": end, "total": len(d.runes), "text": string(d.runes[start:end])})
}

// GET /api/reader/{id}/epub/chapter/{n}
func (s *Server) handleReaderEpubChapter(w http.ResponseWriter, r *http.Request) {
	_, book, ok := s.readerBook(w, r)
	if !ok {
		return
	}
	if book.Format != "epub" {
		writeErr(w, http.StatusBadRequest, "该书籍不是 EPUB")
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效章节")
		return
	}
	d, err := s.loadEpub(r, book)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	token := r.URL.Query().Get("token")
	d.mu.Lock()
	html, err := d.e.ChapterHTML(n, func(p string) string {
		u := fmt.Sprintf("/api/reader/%d/epub/res/%s", book.ID, escapePath(p))
		if token != "" {
			u += "?token=" + url.QueryEscape(token)
		}
		return u
	})
	total := len(d.e.Chapters)
	d.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"index": n, "total": total, "html": html})
}

func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

// GET /api/reader/{id}/epub/res/{path...}
func (s *Server) handleReaderEpubResource(w http.ResponseWriter, r *http.Request) {
	_, book, ok := s.readerBook(w, r)
	if !ok {
		return
	}
	d, err := s.loadEpub(r, book)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	d.mu.Lock()
	data, mt, err := d.e.Resource(r.PathValue("path"))
	d.mu.Unlock()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	name := strings.ToLower(r.PathValue("path"))
	ext := path.Ext(name)
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".avif":
		// raster images: serve as detected
	case ".svg":
		clean := booktext.SanitizeSVG(data)
		if clean == nil {
			http.NotFound(w, r)
			return
		}
		data = clean
		mt = "image/svg+xml"
	case ".css":
		mt = "text/css; charset=utf-8"
	case ".ttf", ".otf", ".woff", ".woff2":
		mt = "font/" + strings.TrimPrefix(ext, ".")
	default:
		// Never serve HTML, XHTML, scripts or unknown types as active content
		// on the app origin.
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		_, _ = w.Write(data)
		return
	}
	w.Header().Set("Content-Type", mt)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Even if opened directly, nothing in the resource may run or load.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src data:; style-src 'unsafe-inline'; font-src data:; sandbox")
	_, _ = w.Write(data)
}

// GET /api/reader/{id}/pdf/page/{n}?w=
func (s *Server) handleReaderPDFPage(w http.ResponseWriter, r *http.Request) {
	_, book, ok := s.readerBook(w, r)
	if !ok {
		return
	}
	if book.Format != "pdf" || s.PDF == nil {
		writeErr(w, http.StatusBadRequest, "该书籍不是 PDF")
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效页码")
		return
	}
	width, _ := strconv.Atoi(r.URL.Query().Get("w"))
	if width == 0 {
		width = 1200
	}
	// Snap widths to limit cache variants.
	switch {
	case width <= 600:
		width = 600
	case width <= 1000:
		width = 1000
	case width <= 1400:
		width = 1400
	case width <= 1800:
		width = 1800
	default:
		width = 2200
	}
	doc, err := s.PDF.Ensure(r.Context(), book.ID, s.fingerprint(book), func(dst string) error {
		return s.downloadToFile(r, book, dst)
	})
	if err != nil {
		writeErr(w, http.StatusBadGateway, "打开 PDF 失败: "+err.Error())
		return
	}
	if n < 1 || n > doc.Pages {
		writeErr(w, http.StatusNotFound, "页码超出范围")
		return
	}
	p, err := s.PDF.Render(r.Context(), doc, n, width)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	f, err := os.Open(p)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取页面失败")
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	if st != nil {
		w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	}
	_, _ = io.Copy(w, f)
}

var _ = utf8.RuneCountInString
