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
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type TOCItem struct {
	Title string `json:"title"`
	Page  int    `json:"page"` // 1-based, 0 if unknown
	Level int    `json:"level"`
}

type Doc struct {
	Pages int
	TOC   []TOCItem
	Dir   string
}

type Manager struct {
	Root     string
	MaxBytes int64
	sem      chan struct{}

	mu    sync.Mutex
	locks map[string]*sync.Mutex
	docs  map[string]*Doc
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
		if err := os.MkdirAll(filepath.Join(dir, "pages"), 0o755); err != nil {
			return nil, err
		}
		tmp := src + ".part"
		if err := fetch(tmp); err != nil {
			os.Remove(tmp)
			return nil, err
		}
		if err := os.Rename(tmp, src); err != nil {
			return nil, err
		}
		// Drop older cached versions of the same book.
		m.dropOtherVersions(bookID, key)
	}
	pages, err := pageCount(ctx, src)
	if err != nil {
		os.Remove(src)
		return nil, err
	}
	toc := outline(ctx, src)
	d := &Doc{Pages: pages, TOC: toc, Dir: dir}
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

func touch(p string) {
	now := time.Now()
	_ = os.Chtimes(p, now, now)
}

func pageCount(ctx context.Context, src string) (int, error) {
	cmd := exec.CommandContext(ctx, "pdfinfo", src)
	out, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("无法读取 PDF 信息: %w", err)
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
