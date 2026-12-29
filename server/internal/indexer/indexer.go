// Package indexer parses books once (after upload, on upgrade, or on rebuild)
// and stores the results under DB_DIR/index so reading never needs WebDAV.
package indexer

import (
	"archive/zip"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/booktext"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/db"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/pdfpages"
)

// StandardWidth is the single resolution (pixels) used for pre-rendered PDF pages.
const StandardWidth = 2800

const runeStride = 4096

type Indexer struct {
	Store *db.Store
	Root  string
	PDF   *pdfpages.Manager
	// Fetch downloads a book from its stored WebDAV path into dst.
	Fetch func(bookID int64, dst string) error

	mu       sync.Mutex
	locks    map[int64]*sync.Mutex
	queue    []int64
	queued   map[int64]bool
	priority []int64
	wake     chan struct{}
	sources  map[int64]string // local source files kept from uploads

	renderQ    []int64
	renderSeen map[int64]bool
	renderWake chan struct{}

	rbMu    sync.Mutex
	rebuild RebuildStatus
}

type RebuildStatus struct {
	Running  bool     `json:"running"`
	Total    int      `json:"total"`
	Done     int      `json:"done"`
	Failed   int      `json:"failed"`
	Failures []string `json:"failures"`
}

func New(store *db.Store, root string, pdf *pdfpages.Manager, fetch func(int64, string) error) *Indexer {
	_ = os.MkdirAll(root, 0o755)
	return &Indexer{
		Store: store, Root: root, PDF: pdf, Fetch: fetch,
		locks: map[int64]*sync.Mutex{}, queued: map[int64]bool{}, sources: map[int64]string{},
		wake: make(chan struct{}, 1), renderSeen: map[int64]bool{}, renderWake: make(chan struct{}, 1),
	}
}

func (x *Indexer) Dir(id int64) string { return filepath.Join(x.Root, strconv.FormatInt(id, 10)) }

func (x *Indexer) lockFor(id int64) *sync.Mutex {
	x.mu.Lock()
	defer x.mu.Unlock()
	l, ok := x.locks[id]
	if !ok {
		l = &sync.Mutex{}
		x.locks[id] = l
	}
	return l
}

// Start launches the background workers and queues books that are not indexed.
func (x *Indexer) Start() {
	go x.worker()
	go x.renderWorker()
	ids, err := x.Store.BooksNeedingIndex()
	if err != nil {
		log.Printf("[WARN] index queue: %v", err)
		return
	}
	for _, id := range ids {
		_ = x.Store.SetIndexStatus(id, "pending", "")
		x.Enqueue(id, false)
	}
	if len(ids) > 0 {
		log.Printf("[INFO] queued %d book(s) for indexing", len(ids))
	}
	// Resume unfinished PDF pre-rendering for ready PDFs.
	if refs, err := x.Store.ListBookRefs(); err == nil {
		for _, b := range refs {
			if b.Format != "pdf" {
				continue
			}
			if rec, err := x.Store.GetIndex(b.ID); err == nil && rec.Status == "ready" {
				x.dropStaleRenders(b.ID)
				if _, err := os.Stat(filepath.Join(x.Dir(b.ID), renderDoneName)); err != nil {
					x.queueRender(b.ID)
				}
			}
		}
	}
}

// KeepSource copies an upload temp file so indexing does not need WebDAV.
func (x *Indexer) KeepSource(id int64, tmp string) error {
	dir := filepath.Join(x.Root, "incoming")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dst := filepath.Join(dir, strconv.FormatInt(id, 10))
	if err := copyFile(tmp, dst); err != nil {
		return err
	}
	x.mu.Lock()
	x.sources[id] = dst
	x.mu.Unlock()
	return nil
}

func (x *Indexer) Enqueue(id int64, priority bool) {
	x.mu.Lock()
	if priority {
		x.priority = append(x.priority, id)
	} else if !x.queued[id] {
		x.queue = append(x.queue, id)
		x.queued[id] = true
	}
	x.mu.Unlock()
	select {
	case x.wake <- struct{}{}:
	default:
	}
}

func (x *Indexer) worker() {
	for {
		x.mu.Lock()
		var id int64
		have := false
		if len(x.priority) > 0 {
			id = x.priority[0]
			x.priority = x.priority[1:]
			have = true
		} else if len(x.queue) > 0 {
			id = x.queue[0]
			x.queue = x.queue[1:]
			delete(x.queued, id)
			have = true
		}
		x.mu.Unlock()
		if !have {
			<-x.wake
			continue
		}
		if rec, err := x.Store.GetIndex(id); err == nil && rec.Status == "ready" {
			continue
		}
		if err := x.IndexBook(id, false); err != nil {
			log.Printf("[WARN] indexing book %d failed: %v", id, err)
		}
	}
}

// EnsureReady makes a book readable. If it is not indexed yet it is indexed
// right away (in preference to queued background work).
func (x *Indexer) EnsureReady(id int64) (*db.IndexRecord, error) {
	rec, err := x.Store.GetIndex(id)
	if err == nil && rec.Status == "ready" {
		return rec, nil
	}
	if err := x.IndexBook(id, false); err != nil {
		return nil, err
	}
	return x.Store.GetIndex(id)
}

// IndexBook parses one book. When force is set the book is re-parsed even if
// it is already indexed; the previous index is kept if re-parsing fails.
func (x *Indexer) IndexBook(id int64, force bool) error {
	l := x.lockFor(id)
	l.Lock()
	defer l.Unlock()
	prev, _ := x.Store.GetIndex(id)
	hadReady := prev != nil && prev.Status == "ready" && x.filesPresent(id, prev.Format)
	if hadReady && !force {
		return nil
	}
	ref, err := x.Store.GetBookRef(id)
	if err != nil {
		return err
	}
	if !hadReady {
		_ = x.Store.SetIndexStatus(id, "indexing", "")
	}

	// Locate a local source: upload copy, existing index source, old PDF cache, else WebDAV.
	src := ""
	cleanup := ""
	x.mu.Lock()
	if p, ok := x.sources[id]; ok {
		if _, err := os.Stat(p); err == nil {
			src = p
		}
	}
	x.mu.Unlock()
	if src == "" {
		if p := filepath.Join(x.Root, "incoming", strconv.FormatInt(id, 10)); fileOK(p) {
			src = p
			x.mu.Lock()
			x.sources[id] = p
			x.mu.Unlock()
		}
	}
	if src == "" && !force {
		if p := filepath.Join(x.Dir(id), "source"+srcExt(ref.Format)); fileOK(p) {
			src = p
		}
	}
	if src == "" && !force && ref.Format == "pdf" && x.PDF != nil {
		if p := x.PDF.FindCachedSource(id); p != "" {
			src = p
		}
	}
	if src == "" && !force && ref.Format == "epub" {
		if p := x.findOldEpub(id); p != "" {
			src = p
		}
	}
	if src == "" {
		if x.Fetch == nil {
			err := errors.New("无法获取书籍文件")
			_ = x.Store.MarkIndexFailed(id, err.Error(), hadReady)
			return err
		}
		tmp := filepath.Join(x.Root, "incoming", fmt.Sprintf("fetch-%d", id))
		_ = os.MkdirAll(filepath.Dir(tmp), 0o755)
		if err := x.Fetch(id, tmp); err != nil {
			os.Remove(tmp)
			msg := "无法从 WebDAV 获取文件: " + err.Error()
			_ = x.Store.MarkIndexFailed(id, msg, hadReady)
			return errors.New(msg)
		}
		src = tmp
		cleanup = tmp
	}
	if cleanup != "" {
		defer os.Remove(cleanup)
	}

	staging := x.Dir(id) + ".new"
	os.RemoveAll(staging)
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return err
	}
	rec := &db.IndexRecord{BookID: id, Format: ref.Format}
	switch ref.Format {
	case "txt", "md":
		err = indexText(src, staging, ref.Format, rec)
	case "epub":
		err = indexEpub(src, staging, id, rec)
	case "pdf":
		err = x.indexPDF(src, staging, rec)
	default:
		// Formats without an online reader: keep a local copy only.
		err = copyFile(src, filepath.Join(staging, "source"+srcExt(ref.Format)))
	}
	if err != nil {
		os.RemoveAll(staging)
		_ = x.Store.MarkIndexFailed(id, err.Error(), hadReady)
		return err
	}
	// A missing or unreadable cover must not prevent reading the book.
	if ref.Format == "pdf" || ref.Format == "epub" {
		if cerr := generateCover(ref.Format, src, staging, rec); cerr != nil {
			_ = os.Remove(filepath.Join(staging, coverFileName))
			log.Printf("[WARN] cover for book %d: %v", id, cerr)
		}
	}
	// Swap the new index into place.
	old := x.Dir(id) + ".old"
	os.RemoveAll(old)
	if _, err := os.Stat(x.Dir(id)); err == nil {
		if err := os.Rename(x.Dir(id), old); err != nil {
			os.RemoveAll(staging)
			return err
		}
	}
	if err := os.Rename(staging, x.Dir(id)); err != nil {
		_ = os.Rename(old, x.Dir(id))
		return err
	}
	os.RemoveAll(old)
	if err := x.Store.SaveIndexReady(rec); err != nil {
		return err
	}
	x.mu.Lock()
	if p, ok := x.sources[id]; ok {
		delete(x.sources, id)
		go os.Remove(p)
	}
	x.mu.Unlock()
	if ref.Format == "pdf" {
		x.queueRender(id)
	}
	return nil
}

func (x *Indexer) filesPresent(id int64, format string) bool {
	switch format {
	case "txt", "md":
		return fileOK(filepath.Join(x.Dir(id), "text.utf8"))
	case "pdf":
		return fileOK(filepath.Join(x.Dir(id), "source.pdf"))
	case "epub":
		st, err := os.Stat(filepath.Join(x.Dir(id), "chapters"))
		return err == nil && st.IsDir()
	}
	st, err := os.Stat(x.Dir(id))
	return err == nil && st.IsDir()
}

func (x *Indexer) findOldEpub(id int64) string {
	dir := filepath.Join(filepath.Dir(x.Root), "cache", "epub")
	entries, _ := os.ReadDir(dir)
	prefix := fmt.Sprintf("%d-", id)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix) && strings.HasSuffix(e.Name(), ".epub") {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

func srcExt(format string) string {
	if format == "" {
		return ".bin"
	}
	return "." + format
}

func fileOK(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Size() > 0
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// ---------- TXT / MD ----------

func indexText(src, dir, format string, rec *db.IndexRecord) error {
	raw, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	text, enc := booktext.Decode(raw)
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var chapters []booktext.Chapter
	detected := false
	if format == "md" {
		chapters = booktext.ParseMarkdownHeadings(text)
		detected = len(chapters) > 0
		if len(chapters) == 0 {
			chapters, _ = booktext.ParseTXTChapters(text)
		}
	} else {
		chapters, detected = booktext.ParseTXTChapters(text)
	}
	if chapters == nil {
		chapters = []booktext.Chapter{}
	}
	if err := os.WriteFile(filepath.Join(dir, "text.utf8"), []byte(text), 0o644); err != nil {
		return err
	}
	// Sparse rune -> byte offset table.
	idx, err := os.Create(filepath.Join(dir, "text.idx"))
	if err != nil {
		return err
	}
	total := 0
	var buf [8]byte
	for i := 0; i < len(text); {
		if total%runeStride == 0 {
			binary.LittleEndian.PutUint64(buf[:], uint64(i))
			if _, err := idx.Write(buf[:]); err != nil {
				idx.Close()
				return err
			}
		}
		_, sz := utf8.DecodeRuneInString(text[i:])
		i += sz
		total++
	}
	binary.LittleEndian.PutUint64(buf[:], uint64(len(text)))
	_, _ = idx.Write(buf[:])
	if err := idx.Close(); err != nil {
		return err
	}
	b, _ := json.Marshal(chapters)
	rec.TOCJSON = string(b)
	rec.TOCDetected = detected
	rec.Encoding = enc
	rec.TotalChars = int64(total)
	return copyFile(src, filepath.Join(dir, "source"+srcExt(format)))
}

// ReadText returns runes [start, end) from the stored UTF-8 text without
// loading the whole book.
func (x *Indexer) ReadText(id int64, start, end int, total int64) (string, int, int, error) {
	if start < 0 {
		start = 0
	}
	if int64(start) > total {
		start = int(total)
	}
	if end < start {
		end = start
	}
	if int64(end) > total {
		end = int(total)
	}
	if end-start > 400000 {
		end = start + 400000
	}
	idx, err := os.ReadFile(filepath.Join(x.Dir(id), "text.idx"))
	if err != nil {
		return "", 0, 0, err
	}
	entry := func(k int) int64 {
		if (k+1)*8 > len(idx) {
			k = len(idx)/8 - 1
		}
		return int64(binary.LittleEndian.Uint64(idx[k*8 : k*8+8]))
	}
	block := start / runeStride
	byteStart := entry(block)
	f, err := os.Open(filepath.Join(x.Dir(id), "text.utf8"))
	if err != nil {
		return "", 0, 0, err
	}
	defer f.Close()
	// Read from the block start through the end of the block containing end.
	endBlock := end/runeStride + 1
	byteEnd := entry(endBlock)
	if byteEnd < byteStart {
		byteEnd = byteStart
	}
	buf := make([]byte, byteEnd-byteStart)
	if _, err := f.ReadAt(buf, byteStart); err != nil && err != io.EOF {
		return "", 0, 0, err
	}
	// Skip runes from block start to start, then take end-start runes.
	pos := 0
	for r := block * runeStride; r < start && pos < len(buf); r++ {
		_, sz := utf8.DecodeRune(buf[pos:])
		pos += sz
	}
	from := pos
	for r := start; r < end && pos < len(buf); r++ {
		_, sz := utf8.DecodeRune(buf[pos:])
		pos += sz
	}
	return string(buf[from:pos]), start, end, nil
}

// ---------- EPUB ----------

type EpubChapterInfo struct {
	Index int    `json:"index"`
	Href  string `json:"href"`
	Title string `json:"title"`
	Chars int    `json:"chars"`
}

func indexEpub(src, dir string, id int64, rec *db.IndexRecord) error {
	e, err := booktext.OpenEpub(src)
	if err != nil {
		return err
	}
	defer e.Close()
	if err := os.MkdirAll(filepath.Join(dir, "chapters"), 0o755); err != nil {
		return err
	}
	infos := make([]EpubChapterInfo, 0, len(e.Chapters))
	for i, c := range e.Chapters {
		html, err := e.ChapterHTML(i, func(p string) string {
			return fmt.Sprintf("/api/reader/%d/epub/res/%s", id, escapePath(p))
		})
		if err != nil {
			html = ""
		}
		if err := os.WriteFile(filepath.Join(dir, "chapters", strconv.Itoa(i)+".html"), []byte(html), 0o644); err != nil {
			return err
		}
		infos = append(infos, EpubChapterInfo{Index: c.Index, Href: c.Href, Title: c.Title, Chars: utf8.RuneCountInString(stripTags(html))})
	}
	// Extract resources (images, css, fonts) so reading does not open the zip.
	zr, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		name := path.Clean(f.Name)
		if strings.HasSuffix(f.Name, "/") || strings.HasPrefix(name, "..") || path.IsAbs(name) {
			continue
		}
		ext := strings.ToLower(path.Ext(name))
		switch ext {
		case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".avif", ".svg", ".css", ".ttf", ".otf", ".woff", ".woff2":
		default:
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		dst := filepath.Join(dir, "res", filepath.FromSlash(name))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		out, err := os.Create(dst)
		if err == nil {
			_, _ = io.Copy(out, rc)
			out.Close()
		}
		rc.Close()
	}
	cb, _ := json.Marshal(infos)
	toc := e.TOC
	if toc == nil {
		toc = []booktext.EpubTOCItem{}
	}
	tb, _ := json.Marshal(toc)
	rec.ChaptersJSON = string(cb)
	rec.TOCJSON = string(tb)
	return copyFile(src, filepath.Join(dir, "source.epub"))
}

func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = pathEscape(s)
	}
	return strings.Join(parts, "/")
}

func pathEscape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func stripTags(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (x *Indexer) EpubChapter(id int64, n int) (string, error) {
	b, err := os.ReadFile(filepath.Join(x.Dir(id), "chapters", strconv.Itoa(n)+".html"))
	return string(b), err
}

func (x *Indexer) EpubResource(id int64, name string) ([]byte, error) {
	clean := path.Clean("/" + name)
	return os.ReadFile(filepath.Join(x.Dir(id), "res", filepath.FromSlash(clean)))
}

// ---------- PDF ----------

func (x *Indexer) indexPDF(src, dir string, rec *db.IndexRecord) error {
	dst := filepath.Join(dir, "source.pdf")
	if err := copyFile(src, dst); err != nil {
		return err
	}
	pages, w, h, toc, err := pdfpages.Inspect(dst)
	if err != nil {
		return err
	}
	if toc == nil {
		toc = []pdfpages.TOCItem{}
	}
	tb, _ := json.Marshal(toc)
	rec.Pages = pages
	rec.PageWidth = w
	rec.PageHeight = h
	rec.TOCJSON = string(tb)
	_ = os.MkdirAll(filepath.Join(dir, "pages"), 0o755)
	return nil
}

// renderDoneName marks that every page was pre-rendered at StandardWidth.
// Older versions wrote rendered.done for 1400px pages, so a new name makes
// upgraded books re-render at 2800px automatically.
const renderDoneName = "rendered-w2800.done"

// dropStaleRenders removes page images rendered at other widths and the old marker.
func (x *Indexer) dropStaleRenders(id int64) {
	dir := filepath.Join(x.Dir(id), "pages")
	entries, _ := os.ReadDir(dir)
	suffix := fmt.Sprintf("-w%d.jpg", StandardWidth)
	for _, e := range entries {
		n := e.Name()
		if strings.HasSuffix(n, ".jpg") && !strings.HasSuffix(n, suffix) {
			_ = os.Remove(filepath.Join(dir, n))
		}
	}
	_ = os.Remove(filepath.Join(x.Dir(id), "rendered.done"))
}

func (x *Indexer) PagePath(id int64, page int) string {
	return filepath.Join(x.Dir(id), "pages", fmt.Sprintf("p%d-w%d.jpg", page, StandardWidth))
}

// RenderPage returns a pre-rendered page, rendering it on demand if the
// background pass has not reached it yet.
func (x *Indexer) RenderPage(ctx context.Context, id int64, page, pages int) (string, error) {
	if page < 1 || page > pages {
		return "", errors.New("页码超出范围")
	}
	out := x.PagePath(id, page)
	if fileOK(out) {
		return out, nil
	}
	if x.PDF != nil {
		x.PDF.AcquireRender()
		defer x.PDF.ReleaseRender()
	}
	if fileOK(out) {
		return out, nil
	}
	return out, renderTo(ctx, filepath.Join(x.Dir(id), "source.pdf"), page, out)
}

func renderTo(ctx context.Context, src string, page int, out string) error {
	_ = os.MkdirAll(filepath.Dir(out), 0o755)
	prefix := out + fmt.Sprintf(".tmp-%d", os.Getpid())
	cmd := exec.CommandContext(ctx, "pdftoppm", "-f", strconv.Itoa(page), "-l", strconv.Itoa(page), "-singlefile", "-jpeg", "-jpegopt", "quality=80", "-scale-to-x", strconv.Itoa(StandardWidth), "-scale-to-y", "-1", src, prefix)
	if b, err := cmd.CombinedOutput(); err != nil {
		os.Remove(prefix + ".jpg")
		return fmt.Errorf("渲染 PDF 第 %d 页失败: %v %s", page, err, strings.TrimSpace(string(b)))
	}
	return os.Rename(prefix+".jpg", out)
}

func (x *Indexer) queueRender(id int64) {
	x.mu.Lock()
	if !x.renderSeen[id] {
		x.renderSeen[id] = true
		x.renderQ = append(x.renderQ, id)
	}
	x.mu.Unlock()
	select {
	case x.renderWake <- struct{}{}:
	default:
	}
}

// renderWorker pre-renders PDF pages at low priority.
func (x *Indexer) renderWorker() {
	for {
		x.mu.Lock()
		var id int64
		have := false
		if len(x.renderQ) > 0 {
			id = x.renderQ[0]
			x.renderQ = x.renderQ[1:]
			have = true
		}
		x.mu.Unlock()
		if !have {
			<-x.renderWake
			continue
		}
		rec, err := x.Store.GetIndex(id)
		if err != nil || rec.Status != "ready" || rec.Format != "pdf" {
			x.mu.Lock()
			delete(x.renderSeen, id)
			x.mu.Unlock()
			continue
		}
		ok := true
		for p := 1; p <= rec.Pages; p++ {
			if _, err := x.Store.GetBookRef(id); err != nil {
				ok = false
				break
			}
			out := x.PagePath(id, p)
			if fileOK(out) {
				continue
			}
			if x.PDF != nil {
				x.PDF.WaitIdle()
				x.PDF.AcquireRender()
			}
			err := renderTo(context.Background(), filepath.Join(x.Dir(id), "source.pdf"), p, out)
			if x.PDF != nil {
				x.PDF.ReleaseRender()
			}
			if err != nil {
				ok = false
				log.Printf("[WARN] pre-render book %d page %d: %v", id, p, err)
				break
			}
		}
		x.mu.Lock()
		delete(x.renderSeen, id)
		x.mu.Unlock()
		if ok {
			_ = os.WriteFile(filepath.Join(x.Dir(id), renderDoneName), []byte("ok"), 0o644)
		}
	}
}

// Remove deletes all index data for a book.
func (x *Indexer) Remove(id int64) {
	os.RemoveAll(x.Dir(id))
	os.RemoveAll(x.Dir(id) + ".new")
	os.RemoveAll(x.Dir(id) + ".old")
	x.mu.Lock()
	if p, ok := x.sources[id]; ok {
		os.Remove(p)
		delete(x.sources, id)
	}
	x.mu.Unlock()
}

// ---------- rebuild ----------

func (x *Indexer) RebuildStatus() RebuildStatus {
	x.rbMu.Lock()
	defer x.rbMu.Unlock()
	st := x.rebuild
	if st.Failures == nil {
		st.Failures = []string{}
	}
	return st
}

// StartRebuild re-parses every book recorded by this app in the background.
func (x *Indexer) StartRebuild() (RebuildStatus, bool) {
	x.rbMu.Lock()
	if x.rebuild.Running {
		x.rbMu.Unlock()
		return x.RebuildStatus(), false
	}
	refs, err := x.Store.ListBookRefs()
	if err != nil {
		x.rbMu.Unlock()
		return x.RebuildStatus(), false
	}
	x.rebuild = RebuildStatus{Running: true, Total: len(refs), Failures: []string{}}
	x.rbMu.Unlock()
	go func() {
		for _, b := range refs {
			err := x.rebuildOne(b)
			x.rbMu.Lock()
			x.rebuild.Done++
			if err != nil {
				x.rebuild.Failed++
				x.rebuild.Failures = append(x.rebuild.Failures, fmt.Sprintf("《%s》: %s", b.Title, err.Error()))
			}
			x.rbMu.Unlock()
		}
		x.rbMu.Lock()
		x.rebuild.Running = false
		x.rbMu.Unlock()
	}()
	return x.RebuildStatus(), true
}

func (x *Indexer) rebuildOne(b db.BookRef) error {
	if x.Fetch == nil {
		return errors.New("WebDAV 未配置")
	}
	tmp := filepath.Join(x.Root, "incoming", fmt.Sprintf("rebuild-%d", b.ID))
	_ = os.MkdirAll(filepath.Dir(tmp), 0o755)
	defer os.Remove(tmp)
	if err := x.Fetch(b.ID, tmp); err != nil {
		prev, _ := x.Store.GetIndex(b.ID)
		hadReady := prev != nil && prev.Status == "ready"
		msg := "WebDAV 上找不到文件或读取失败: " + err.Error()
		_ = x.Store.MarkIndexFailed(b.ID, msg, hadReady)
		return errors.New(msg)
	}
	x.mu.Lock()
	x.sources[b.ID] = tmp
	x.mu.Unlock()
	err := x.IndexBook(b.ID, true)
	x.mu.Lock()
	delete(x.sources, b.ID)
	x.mu.Unlock()
	return err
}
