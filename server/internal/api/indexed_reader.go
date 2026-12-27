package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/booktext"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/indexer"
)

// FetchBookFile downloads a book from its stored WebDAV path. Used by the
// indexer for books that have no local copy (upgrade, rebuild).
func (s *Server) FetchBookFile(bookID int64, dst string) error {
	ref, err := s.Store.GetBookRef(bookID)
	if err != nil {
		return err
	}
	client, err := s.getWebDAVClient()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	resp, err := client.Open(ctx, ref.WebDAVPath, "")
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

func (s *Server) indexStatusOf(id int64) (string, string) {
	rec, err := s.Store.GetIndex(id)
	if err != nil {
		return "pending", ""
	}
	return rec.Status, rec.Error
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
	case "pdf", "txt", "md", "epub":
	default:
		out["toc"] = []any{}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, out)
		return
	}
	if s.Index == nil {
		writeErr(w, http.StatusServiceUnavailable, "索引组件不可用")
		return
	}
	rec, err := s.Index.EnsureReady(book.ID)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "打开书籍失败: "+err.Error())
		return
	}
	out["index_status"] = rec.Status
	switch book.Format {
	case "pdf":
		out["pages"] = rec.Pages
		out["page_width"] = rec.PageWidth
		out["page_height"] = rec.PageHeight
		out["render_width"] = indexer.StandardWidth
		out["toc"] = rawOr(rec.TOCJSON, "[]")
	case "txt", "md":
		out["total_chars"] = rec.TotalChars
		out["encoding"] = rec.Encoding
		out["toc"] = rawOr(rec.TOCJSON, "[]")
		out["toc_detected"] = rec.TOCDetected
	case "epub":
		out["chapters"] = rawOr(rec.ChaptersJSON, "[]")
		out["toc"] = rawOr(rec.TOCJSON, "[]")
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

func rawOr(s, def string) json.RawMessage {
	if strings.TrimSpace(s) == "" {
		return json.RawMessage(def)
	}
	return json.RawMessage(s)
}

// GET /api/reader/{id}/text?start=&end=
func (s *Server) handleReaderText(w http.ResponseWriter, r *http.Request) {
	_, book, ok := s.readerBook(w, r)
	if !ok {
		return
	}
	if book.Format != "txt" && book.Format != "md" {
		writeErr(w, http.StatusBadRequest, "该书籍不是文本格式")
		return
	}
	rec, err := s.Index.EnsureReady(book.ID)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "读取文本失败: "+err.Error())
		return
	}
	start, _ := strconv.Atoi(r.URL.Query().Get("start"))
	end := int(rec.TotalChars)
	if v := r.URL.Query().Get("end"); v != "" {
		end, _ = strconv.Atoi(v)
	}
	text, start, end, err := s.Index.ReadText(book.ID, start, end, rec.TotalChars)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取文本失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"start": start, "end": end, "total": rec.TotalChars, "text": text})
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
	if err != nil || n < 0 {
		writeErr(w, http.StatusBadRequest, "无效章节")
		return
	}
	rec, err := s.Index.EnsureReady(book.ID)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	html, err := s.Index.EpubChapter(book.ID, n)
	if err != nil {
		writeErr(w, http.StatusNotFound, "章节不存在")
		return
	}
	var chapters []indexer.EpubChapterInfo
	_ = json.Unmarshal([]byte(rec.ChaptersJSON), &chapters)
	writeJSON(w, http.StatusOK, map[string]any{"index": n, "total": len(chapters), "html": html})
}

// GET /api/reader/{id}/epub/res/{path...}
func (s *Server) handleReaderEpubResource(w http.ResponseWriter, r *http.Request) {
	_, book, ok := s.readerBook(w, r)
	if !ok {
		return
	}
	if _, err := s.Index.EnsureReady(book.ID); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	data, err := s.Index.EpubResource(book.ID, r.PathValue("path"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	name := strings.ToLower(r.PathValue("path"))
	ext := path.Ext(name)
	mt := "application/octet-stream"
	switch ext {
	case ".jpg", ".jpeg":
		mt = "image/jpeg"
	case ".png":
		mt = "image/png"
	case ".gif":
		mt = "image/gif"
	case ".webp":
		mt = "image/webp"
	case ".bmp":
		mt = "image/bmp"
	case ".avif":
		mt = "image/avif"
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
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src data:; style-src 'unsafe-inline'; font-src data:; sandbox")
	_, _ = w.Write(data)
}

// GET /api/reader/{id}/pdf/page/{n}
// Pages are served from the pre-rendered standard resolution.
func (s *Server) handleReaderPDFPage(w http.ResponseWriter, r *http.Request) {
	_, book, ok := s.readerBook(w, r)
	if !ok {
		return
	}
	if book.Format != "pdf" {
		writeErr(w, http.StatusBadRequest, "该书籍不是 PDF")
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效页码")
		return
	}
	rec, err := s.Index.EnsureReady(book.ID)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "打开 PDF 失败: "+err.Error())
		return
	}
	if n < 1 || n > rec.Pages {
		writeErr(w, http.StatusNotFound, "页码超出范围")
		return
	}
	p, err := s.Index.RenderPage(r.Context(), book.ID, n, rec.Pages)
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

// POST /api/settings/index/rebuild (admin)
func (s *Server) handleRebuildIndex(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	if s.Index == nil {
		writeErr(w, http.StatusServiceUnavailable, "索引组件不可用")
		return
	}
	st, started := s.Index.StartRebuild()
	writeJSON(w, http.StatusOK, map[string]any{"started": started, "rebuild": st, "counts": s.Store.IndexCounts()})
}

// GET /api/settings/index (admin)
func (s *Server) handleIndexStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rebuild": s.Index.RebuildStatus(), "counts": s.Store.IndexCounts()})
}

// GET /api/books/{id}/index
func (s *Server) handleBookIndex(w http.ResponseWriter, r *http.Request) {
	_, book, ok := s.readerBook(w, r)
	if !ok {
		return
	}
	st, msg := s.indexStatusOf(book.ID)
	writeJSON(w, http.StatusOK, map[string]any{"status": st, "error": msg})
}

var _ = fmt.Sprintf
