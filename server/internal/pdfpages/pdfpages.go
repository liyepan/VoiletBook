// Package pdfpages renders PDF pages to images on the server with poppler so
// the browser only downloads the pages it shows.
package pdfpages

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type TOCItem struct {
	Title string `json:"title"`
	Page  int    `json:"page"` // 1-based, 0 if unknown
	Level int    `json:"level"`
}

type Doc struct {
	Pages         int
	Width, Height float64 // page size in points (first page)
	TOC           []TOCItem
	Dir           string
}

type Manager struct {
	Root     string
	MaxBytes int64
	sem      chan struct{}

	mu      sync.Mutex
	locks   map[string]*sync.Mutex
	fetches map[string]*fetchJob
	docs    map[string]*Doc
}

func New(root string, maxBytes int64, concurrency int) *Manager {
	if concurrency < 1 {
		concurrency = 1
	}
	_ = os.MkdirAll(root, 0o755)
	return &Manager{Root: root, MaxBytes: maxBytes, sem: make(chan struct{}, concurrency), locks: map[string]*sync.Mutex{}, docs: map[string]*Doc{}}
}

func keyFor(bookID int64, fingerprint string) string {
	h := sha1.Sum([]byte(fingerprint))
	return fmt.Sprintf("%d-%s", bookID, hex.EncodeToString(h[:6]))
}

func (m *Manager) lockFor(key string) *sync.Mutex {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.locks[key]
	if !ok {
		l = &sync.Mutex{}
		m.locks[key] = l
	}
	return l
}

// Ensure makes sure the source PDF for this book version is cached locally and
// returns its document info. fetch is called only when the source is missing.
func (m *Manager) Ensure(ctx context.Context, bookID int64, fingerprint string, fetch func(dst string) error) (*Doc, error) {
	key := keyFor(bookID, fingerprint)
	m.mu.Lock()
	if d, ok := m.docs[key]; ok {
		m.mu.Unlock()
		touch(filepath.Join(d.Dir, "source.pdf"))
		return d, nil
	}
	m.mu.Unlock()

	l := m.lockFor(key)
	l.Lock()
	defer l.Unlock()
	m.mu.Lock()
	if d, ok := m.docs[key]; ok {
		m.mu.Unlock()
		return d, nil
	}
	m.mu.Unlock()

	dir := filepath.Join(m.Root, key)
	src := filepath.Join(dir, "source.pdf")
	if _, err := os.Stat(src); err != nil {
		// A cached copy of the same file under an older fingerprint (for example
		// one seeded at upload time, before the scanner recorded mtime/etag)
		// can be reused instead of downloading again.
		if old := m.findCompatible(bookID, key, fingerprint); old != "" {
			_ = os.Rename(filepath.Join(m.Root, old), dir)
		}
	}
	if _, err := os.Stat(src); err != nil {
		if err := os.MkdirAll(filepath.Join(dir, "pages"), 0o755); err != nil {
			return nil, err
		}
		// Download in the background, detached from the request: if the browser
		// disconnects or a proxy times out, the transfer still completes and the
		// next request finds the cached file.
		if err := m.fetchDetached(key, src, fetch); err != nil {
			return nil, err
		}
		// Drop older cached versions of the same book.
		m.dropOtherVersions(bookID, key)
	}
	_ = os.WriteFile(filepath.Join(dir, "fingerprint"), []byte(fingerprint), 0o644)
	pages, err := pageCount(context.Background(), src)
	if err != nil {
		os.Remove(src)
		return nil, err
	}
	toc := outline(context.Background(), src)
	pw, ph := pageSize(src)
	d := &Doc{Pages: pages, TOC: toc, Dir: dir, Width: pw, Height: ph}
	m.mu.Lock()
	m.docs[key] = d
	m.mu.Unlock()
	go m.evict()
	return d, nil
}

func (m *Manager) dropOtherVersions(bookID int64, keep string) {
	entries, _ := os.ReadDir(m.Root)
	prefix := fmt.Sprintf("%d-", bookID)
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), prefix) && e.Name() != keep {
			os.RemoveAll(filepath.Join(m.Root, e.Name()))
			m.mu.Lock()
			delete(m.docs, e.Name())
			m.mu.Unlock()
		}
	}
}

var rePageSize = regexp.MustCompile(`(?m)^Page(?: size| \d+ size):\s+([0-9.]+) x ([0-9.]+)`)

func pageSize(src string) (float64, float64) {
	out, err := exec.Command("pdfinfo", src).Output()
	if err != nil {
		return 0, 0
	}
	m := rePageSize.FindSubmatch(out)
	if m == nil {
		return 0, 0
	}
	w, _ := strconv.ParseFloat(string(m[1]), 64)
	h, _ := strconv.ParseFloat(string(m[2]), 64)
	return w, h
}

func touch(p string) {
	now := time.Now()
	_ = os.Chtimes(p, now, now)
}

func toolError(prefix string, err error, stderr string) error {
	msg := strings.TrimSpace(stderr)
	if msg == "" {
		return fmt.Errorf("%s: %w", prefix, err)
	}
	if len(msg) > 500 {
		msg = msg[:500]
	}
	return fmt.Errorf("%s: %w: %s", prefix, err, msg)
}

func pageCount(ctx context.Context, src string) (int, error) {
	cmd := exec.CommandContext(ctx, "pdfinfo", src)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return 0, toolError("无法读取 PDF 信息", err, stderr.String())
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "Pages:") {
			n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "Pages:")))
			if err == nil && n > 0 {
				return n, nil
			}
		}
	}
	return 0, errors.New("无法确定 PDF 页数")
}

type xmlNode struct {
	XMLName  xml.Name
	Page     string    `xml:"page,attr"`
	Text     string    `xml:",chardata"`
	Children []xmlNode `xml:",any"`
}

func outline(ctx context.Context, src string) []TOCItem {
	cmd := exec.CommandContext(ctx, "pdftohtml", "-xml", "-i", "-q", "-f", "1", "-l", "1", "-stdout", src)
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return nil
	}
	i := bytes.Index(out, []byte("<outline>"))
	if i < 0 {
		return nil
	}
	var root xmlNode
	dec := xml.NewDecoder(bytes.NewReader(out[i:]))
	dec.Strict = false
	if err := dec.Decode(&root); err != nil {
		return nil
	}
	var items []TOCItem
	var walk func(n xmlNode, level int)
	walk = func(n xmlNode, level int) {
		for _, c := range n.Children {
			switch c.XMLName.Local {
			case "item":
				p, _ := strconv.Atoi(c.Page)
				items = append(items, TOCItem{Title: strings.Join(strings.Fields(c.Text), " "), Page: p, Level: level})
			case "outline":
				walk(c, level+1)
			}
		}
	}
	walk(root, 0)
	return items
}

var reWidth = regexp.MustCompile(`^[0-9]+$`)

// Render returns the path of a rendered page image, rendering it if needed.
func (m *Manager) Render(ctx context.Context, d *Doc, page, width int) (string, error) {
	if page < 1 || page > d.Pages {
		return "", fmt.Errorf("页码超出范围")
	}
	if width < 200 {
		width = 200
	}
	if width > 2400 {
		width = 2400
	}
	out := filepath.Join(d.Dir, "pages", fmt.Sprintf("p%d-w%d.jpg", page, width))
	if st, err := os.Stat(out); err == nil && st.Size() > 0 {
		touch(out)
		return out, nil
	}
	select {
	case m.sem <- struct{}{}:
		defer func() { <-m.sem }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if st, err := os.Stat(out); err == nil && st.Size() > 0 {
		return out, nil
	}
	src := filepath.Join(d.Dir, "source.pdf")
	tmpPrefix := filepath.Join(d.Dir, "pages", fmt.Sprintf("tmp-%d-%d-%d", page, width, time.Now().UnixNano()))
	cmd := exec.CommandContext(ctx, "pdftoppm", "-f", strconv.Itoa(page), "-l", strconv.Itoa(page), "-singlefile", "-jpeg", "-jpegopt", "quality=82", "-scale-to-x", strconv.Itoa(width), "-scale-to-y", "-1", src, tmpPrefix)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		os.Remove(tmpPrefix + ".jpg")
		return "", fmt.Errorf("渲染 PDF 第 %d 页失败: %v %s", page, err, strings.TrimSpace(stderr.String()))
	}
	if err := os.Rename(tmpPrefix+".jpg", out); err != nil {
		return "", err
	}
	_ = reWidth
	go m.evict()
	return out, nil
}

// evict removes least recently used cached files when the cache exceeds MaxBytes.
func (m *Manager) evict() {
	if m.MaxBytes <= 0 {
		return
	}
	type entry struct {
		path string
		size int64
		mod  time.Time
		src  bool
	}
	var files []entry
	var total int64
	_ = filepath.Walk(m.Root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		files = append(files, entry{p, info.Size(), info.ModTime(), strings.HasSuffix(p, "source.pdf")})
		total += info.Size()
		return nil
	})
	if total <= m.MaxBytes {
		return
	}
	// Evict rendered pages first, then source files.
	sort.Slice(files, func(i, j int) bool {
		if files[i].src != files[j].src {
			return !files[i].src
		}
		return files[i].mod.Before(files[j].mod)
	})
	for _, f := range files {
		if total <= m.MaxBytes*9/10 {
			break
		}
		if strings.Contains(filepath.Base(f.path), "tmp-") || strings.HasSuffix(f.path, ".part") {
			continue
		}
		if os.Remove(f.path) == nil {
			total -= f.size
			if f.src {
				dir := filepath.Dir(f.path)
				m.mu.Lock()
				delete(m.docs, filepath.Base(dir))
				m.mu.Unlock()
			}
		}
	}
}

// RemoveBook drops all cached data for a book.
func (m *Manager) RemoveBook(bookID int64) {
	m.dropOtherVersions(bookID, "")
}

// fetchDetached runs fetch into src via a temp file in a goroutine that is not
// cancelled when callers go away. Concurrent callers share one transfer.
func (m *Manager) fetchDetached(key, src string, fetch func(dst string) error) error {
	m.mu.Lock()
	if m.fetches == nil {
		m.fetches = map[string]*fetchJob{}
	}
	j, ok := m.fetches[key]
	if !ok {
		j = &fetchJob{done: make(chan struct{})}
		m.fetches[key] = j
		go func() {
			tmp := src + ".part"
			err := fetch(tmp)
			if err == nil {
				err = os.Rename(tmp, src)
			}
			if err != nil {
				os.Remove(tmp)
			}
			j.err = err
			m.mu.Lock()
			delete(m.fetches, key)
			m.mu.Unlock()
			close(j.done)
		}()
	}
	m.mu.Unlock()
	<-j.done
	return j.err
}

type fetchJob struct {
	done chan struct{}
	err  error
}

func splitFP(fp string) (size, mtime, etag string) {
	parts := strings.SplitN(fp, "|", 4)
	for len(parts) < 3 {
		parts = append(parts, "")
	}
	return parts[0], parts[1], parts[2]
}

func compatibleFP(old, cur string) bool {
	os, om, oe := splitFP(old)
	cs, cm, ce := splitFP(cur)
	if os != cs {
		return false
	}
	if om != "" && cm != "" && om != cm {
		return false
	}
	if oe != "" && ce != "" && oe != ce {
		return false
	}
	return true
}

func (m *Manager) findCompatible(bookID int64, key, fingerprint string) string {
	entries, _ := os.ReadDir(m.Root)
	prefix := fmt.Sprintf("%d-", bookID)
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), prefix) || e.Name() == key {
			continue
		}
		if _, err := os.Stat(filepath.Join(m.Root, e.Name(), "source.pdf")); err != nil {
			continue
		}
		old, err := os.ReadFile(filepath.Join(m.Root, e.Name(), "fingerprint"))
		if err != nil {
			continue
		}
		if compatibleFP(string(old), fingerprint) {
			return e.Name()
		}
	}
	return ""
}

// Seed stores a local copy of a PDF (for example the upload temp file) in the
// cache so the book opens without downloading it back from WebDAV.
func (m *Manager) Seed(bookID int64, fingerprint, localPath string) error {
	key := keyFor(bookID, fingerprint)
	l := m.lockFor(key)
	l.Lock()
	defer l.Unlock()
	dir := filepath.Join(m.Root, key)
	src := filepath.Join(dir, "source.pdf")
	if _, err := os.Stat(src); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Join(dir, "pages"), 0o755); err != nil {
		return err
	}
	in, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := src + ".seed"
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
	if err := os.Rename(tmp, src); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "fingerprint"), []byte(fingerprint), 0o644)
}

// Inspect returns page count, first page size and outline of a local PDF.
func Inspect(src string) (int, float64, float64, []TOCItem, error) {
	pages, err := pageCount(context.Background(), src)
	if err != nil {
		return 0, 0, 0, nil, err
	}
	w, h := pageSize(src)
	return pages, w, h, outline(context.Background(), src), nil
}

// FindCachedSource returns a source PDF cached by older versions, if any.
func (m *Manager) FindCachedSource(bookID int64) string {
	entries, _ := os.ReadDir(m.Root)
	prefix := fmt.Sprintf("%d-", bookID)
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
			p := filepath.Join(m.Root, e.Name(), "source.pdf")
			if st, err := os.Stat(p); err == nil && st.Size() > 0 {
				return p
			}
		}
	}
	return ""
}

var fgWaiters int32

func (m *Manager) AcquireRender() {
	atomic.AddInt32(&fgWaiters, 1)
	m.sem <- struct{}{}
	atomic.AddInt32(&fgWaiters, -1)
}

func (m *Manager) ReleaseRender() { <-m.sem }

// WaitIdle lets foreground renders go first.
func (m *Manager) WaitIdle() {
	for atomic.LoadInt32(&fgWaiters) > 0 || len(m.sem) >= cap(m.sem) {
		time.Sleep(50 * time.Millisecond)
	}
}
