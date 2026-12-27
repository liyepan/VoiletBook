package booktext

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"strings"
)

type EpubChapter struct {
	Index int    `json:"index"`
	Href  string `json:"href"`
	Title string `json:"title"`
}

type EpubTOCItem struct {
	Title   string `json:"title"`
	Chapter int    `json:"chapter"` // spine index, -1 if unresolved
	Anchor  string `json:"anchor"`
	Level   int    `json:"level"`
}

type Epub struct {
	zr       *zip.ReadCloser
	files    map[string]*zip.File
	opfDir   string
	Title    string
	Chapters []EpubChapter
	TOC      []EpubTOCItem
	manifest map[string]opfItem
	spineIDs []string
}

type opfItem struct {
	ID         string `xml:"id,attr"`
	Href       string `xml:"href,attr"`
	MediaType  string `xml:"media-type,attr"`
	Properties string `xml:"properties,attr"`
}

func OpenEpub(p string) (*Epub, error) {
	zr, err := zip.OpenReader(p)
	if err != nil {
		return nil, fmt.Errorf("无法打开 EPUB: %w", err)
	}
	e := &Epub{zr: zr, files: map[string]*zip.File{}}
	for _, f := range zr.File {
		e.files[f.Name] = f
		if un, err := url.PathUnescape(f.Name); err == nil {
			e.files[un] = f
		}
	}
	if err := e.parse(); err != nil {
		zr.Close()
		return nil, err
	}
	return e, nil
}

func (e *Epub) Close() error { return e.zr.Close() }

func (e *Epub) read(name string) ([]byte, error) {
	f, ok := e.files[name]
	if !ok {
		return nil, fmt.Errorf("EPUB 中缺少 %s", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, 64<<20))
}

func (e *Epub) parse() error {
	container, err := e.read("META-INF/container.xml")
	if err != nil {
		return err
	}
	var c struct {
		Rootfiles []struct {
			FullPath string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := xml.Unmarshal(container, &c); err != nil || len(c.Rootfiles) == 0 {
		return fmt.Errorf("EPUB container.xml 无效")
	}
	opfPath := c.Rootfiles[0].FullPath
	e.opfDir = path.Dir(opfPath)
	opf, err := e.read(opfPath)
	if err != nil {
		return err
	}
	var pkg struct {
		Title string    `xml:"metadata>title"`
		Items []opfItem `xml:"manifest>item"`
		Spine struct {
			TOC      string `xml:"toc,attr"`
			ItemRefs []struct {
				IDRef  string `xml:"idref,attr"`
				Linear string `xml:"linear,attr"`
			} `xml:"itemref"`
		} `xml:"spine"`
	}
	if err := xml.Unmarshal(opf, &pkg); err != nil {
		return fmt.Errorf("EPUB OPF 无效: %w", err)
	}
	e.Title = strings.TrimSpace(pkg.Title)
	e.manifest = map[string]opfItem{}
	var navHref, ncxHref string
	for _, it := range pkg.Items {
		e.manifest[it.ID] = it
		if strings.Contains(it.Properties, "nav") {
			navHref = it.Href
		}
		if it.MediaType == "application/x-dtbncx+xml" {
			ncxHref = it.Href
		}
	}
	if pkg.Spine.TOC != "" {
		if it, ok := e.manifest[pkg.Spine.TOC]; ok {
			ncxHref = it.Href
		}
	}
	spineIndex := map[string]int{}
	for _, ref := range pkg.Spine.ItemRefs {
		it, ok := e.manifest[ref.IDRef]
		if !ok {
			continue
		}
		href := e.resolve(e.opfDir, it.Href)
		spineIndex[href] = len(e.Chapters)
		e.Chapters = append(e.Chapters, EpubChapter{Index: len(e.Chapters), Href: href})
	}
	if len(e.Chapters) == 0 {
		return fmt.Errorf("EPUB 没有可阅读的章节")
	}
	if navHref != "" {
		if data, err := e.read(e.resolve(e.opfDir, navHref)); err == nil {
			e.TOC = parseNav(data, path.Dir(e.resolve(e.opfDir, navHref)), spineIndex)
		}
	}
	if len(e.TOC) == 0 && ncxHref != "" {
		if data, err := e.read(e.resolve(e.opfDir, ncxHref)); err == nil {
			e.TOC = parseNCX(data, path.Dir(e.resolve(e.opfDir, ncxHref)), spineIndex)
		}
	}
	// Fill chapter titles from TOC.
	for _, t := range e.TOC {
		if t.Chapter >= 0 && t.Chapter < len(e.Chapters) && e.Chapters[t.Chapter].Title == "" {
			e.Chapters[t.Chapter].Title = t.Title
		}
	}
	for i := range e.Chapters {
		if e.Chapters[i].Title == "" {
			e.Chapters[i].Title = fmt.Sprintf("第 %d 节", i+1)
		}
	}
	if len(e.TOC) == 0 {
		for _, ch := range e.Chapters {
			e.TOC = append(e.TOC, EpubTOCItem{Title: ch.Title, Chapter: ch.Index, Level: 0})
		}
	}
	return nil
}

func (e *Epub) resolve(dir, href string) string {
	href = strings.SplitN(href, "#", 2)[0]
	if un, err := url.PathUnescape(href); err == nil {
		href = un
	}
	if dir == "." || dir == "" {
		return path.Clean(href)
	}
	return path.Clean(path.Join(dir, href))
}

func splitAnchor(href string) (string, string) {
	if i := strings.IndexByte(href, '#'); i >= 0 {
		a := href[i+1:]
		if un, err := url.PathUnescape(a); err == nil {
			a = un
		}
		return href[:i], a
	}
	return href, ""
}

func resolveIn(dir, href string) string {
	if un, err := url.PathUnescape(href); err == nil {
		href = un
	}
	if dir == "." || dir == "" {
		return path.Clean(href)
	}
	return path.Clean(path.Join(dir, href))
}

// parseNav reads an EPUB 3 nav document's toc nav.
func parseNav(data []byte, dir string, spine map[string]int) []EpubTOCItem {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.AutoClose = xml.HTMLAutoClose
	dec.Entity = xml.HTMLEntity
	var out []EpubTOCItem
	depth := 0
	inToc := false
	tocDepth := 0
	var cur *EpubTOCItem
	var text strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if name == "nav" {
				typ := ""
				for _, a := range t.Attr {
					if a.Name.Local == "type" {
						typ = a.Value
					}
				}
				if !inToc && (strings.Contains(typ, "toc") || len(out) == 0 && typ == "") {
					inToc = true
					tocDepth = depth
				}
			}
			if inToc && name == "ol" {
				depth++
			}
			if inToc && name == "a" {
				href := ""
				for _, a := range t.Attr {
					if a.Name.Local == "href" {
						href = a.Value
					}
				}
				file, anchor := splitAnchor(href)
				ch := -1
				if idx, ok := spine[resolveIn(dir, file)]; ok {
					ch = idx
				}
				lvl := depth - 1
				if lvl < 0 {
					lvl = 0
				}
				out = append(out, EpubTOCItem{Chapter: ch, Anchor: anchor, Level: lvl})
				cur = &out[len(out)-1]
				text.Reset()
			}
		case xml.CharData:
			if cur != nil {
				text.Write(t)
			}
		case xml.EndElement:
			name := strings.ToLower(t.Name.Local)
			if name == "a" && cur != nil {
				cur.Title = strings.Join(strings.Fields(text.String()), " ")
				cur = nil
			}
			if inToc && name == "ol" {
				depth--
			}
			if inToc && name == "nav" {
				inToc = false
				_ = tocDepth
			}
		}
	}
	return out
}

type ncxPoint struct {
	Label struct {
		Text string `xml:"text"`
	} `xml:"navLabel"`
	Content struct {
		Src string `xml:"src,attr"`
	} `xml:"content"`
	Points []ncxPoint `xml:"navPoint"`
}

func parseNCX(data []byte, dir string, spine map[string]int) []EpubTOCItem {
	var doc struct {
		Points []ncxPoint `xml:"navMap>navPoint"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil
	}
	var out []EpubTOCItem
	var walk func(pts []ncxPoint, level int)
	walk = func(pts []ncxPoint, level int) {
		for _, p := range pts {
			file, anchor := splitAnchor(p.Content.Src)
			ch := -1
			if idx, ok := spine[resolveIn(dir, file)]; ok {
				ch = idx
			}
			out = append(out, EpubTOCItem{Title: strings.Join(strings.Fields(p.Label.Text), " "), Chapter: ch, Anchor: anchor, Level: level})
			walk(p.Points, level+1)
		}
	}
	walk(doc.Points, 0)
	return out
}

var (
	reScript   = regexp.MustCompile(`(?is)<(script|style|iframe|object|embed|noscript)\b[^>]*>.*?</\s*(script|style|iframe|object|embed|noscript)\s*>`)
	reOnAttr   = regexp.MustCompile(`(?i)\s+on[a-z]+\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
	reJSURL    = regexp.MustCompile(`(?i)(href|src)\s*=\s*("|')\s*javascript:[^"']*("|')`)
	reBody     = regexp.MustCompile(`(?is)<body\b[^>]*>(.*)</body\s*>`)
	reImgSrc   = regexp.MustCompile(`(?i)(<img\b[^>]*?\ssrc\s*=\s*)("|')([^"']+)("|')`)
	reSVGImage = regexp.MustCompile(`(?i)(<(?:image)\b[^>]*?\s(?:xlink:)?href\s*=\s*)("|')([^"']+)("|')`)
)

// ChapterHTML returns sanitized body HTML of a spine item. Image sources are
// rewritten with rewriteImg(zipPath) so they point at the server.
func (e *Epub) ChapterHTML(i int, rewriteImg func(zipPath string) string) (string, error) {
	if i < 0 || i >= len(e.Chapters) {
		return "", fmt.Errorf("章节不存在")
	}
	href := e.Chapters[i].Href
	data, err := e.read(href)
	if err != nil {
		return "", err
	}
	s := string(data)
	if m := reBody.FindStringSubmatch(s); m != nil {
		s = m[1]
	}
	s = reScript.ReplaceAllString(s, "")
	s = reOnAttr.ReplaceAllString(s, "")
	s = reJSURL.ReplaceAllString(s, `$1="#"`)
	dir := path.Dir(href)
	rewrite := func(re *regexp.Regexp) {
		s = re.ReplaceAllStringFunc(s, func(m string) string {
			sub := re.FindStringSubmatch(m)
			src := sub[3]
			if strings.HasPrefix(src, "data:") || strings.Contains(src, "://") {
				return m
			}
			return sub[1] + sub[2] + rewriteImg(resolveIn(dir, src)) + sub[4]
		})
	}
	rewrite(reImgSrc)
	rewrite(reSVGImage)
	return s, nil
}

// Resource returns a file inside the EPUB (images, css).
func (e *Epub) Resource(name string) ([]byte, string, error) {
	data, err := e.read(path.Clean(name))
	if err != nil {
		return nil, "", err
	}
	mt := "application/octet-stream"
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg":
		mt = "image/jpeg"
	case ".png":
		mt = "image/png"
	case ".gif":
		mt = "image/gif"
	case ".svg":
		mt = "image/svg+xml"
	case ".webp":
		mt = "image/webp"
	case ".css":
		mt = "text/css"
	}
	return data, mt, nil
}
