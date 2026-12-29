package booktext

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"net/url"
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// CoverImages passes candidate cover images to save in priority order:
// EPUB 3 cover-image, EPUB 2 <meta name="cover">, guide/named cover pages,
// and finally an image-only first page. It stops when save returns nil.
func (e *Epub) CoverImages(save func([]byte) error) bool {
	type manifestItem struct {
		opfItem
	}
	var container struct {
		Rootfiles []struct {
			FullPath string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	c, err := e.read("META-INF/container.xml")
	if err != nil {
		return false
	}
	if xml.Unmarshal(c, &container) != nil || len(container.Rootfiles) == 0 {
		return false
	}
	opf, err := e.read(container.Rootfiles[0].FullPath)
	if err != nil {
		return false
	}
	var pkg struct {
		Meta []struct {
			Name    string `xml:"name,attr"`
			Content string `xml:"content,attr"`
		} `xml:"metadata>meta"`
		Items []manifestItem `xml:"manifest>item"`
		Guide []struct {
			Type string `xml:"type,attr"`
			Href string `xml:"href,attr"`
		} `xml:"guide>reference"`
	}
	if xml.Unmarshal(opf, &pkg) != nil {
		return false
	}

	visited := map[string]bool{}
	var try func(name string, depth int) bool
	tryRef := func(doc, ref string, depth int) bool {
		ref = strings.TrimSpace(ref)
		if ref == "" {
			return false
		}
		if strings.HasPrefix(strings.ToLower(ref), "data:image/") {
			head, body, ok := strings.Cut(ref, ",")
			if !ok {
				return false
			}
			var data []byte
			if strings.Contains(strings.ToLower(head), ";base64") {
				data, _ = base64.StdEncoding.DecodeString(strings.Join(strings.Fields(body), ""))
			} else {
				s, err := url.PathUnescape(body)
				if err == nil {
					data = []byte(s)
				}
			}
			return len(data) > 0 && save(data) == nil
		}
		if isExternal(ref) || strings.HasPrefix(ref, "#") {
			return false
		}
		ref = strings.SplitN(ref, "#", 2)[0]
		var name string
		if strings.HasPrefix(ref, "/") {
			un, err := url.PathUnescape(ref)
			if err != nil {
				un = ref
			}
			name = strings.TrimPrefix(path.Clean(un), "/")
		} else {
			name = e.resolve(path.Dir(doc), ref)
		}
		return try(name, depth)
	}
	try = func(name string, depth int) bool {
		if depth > 3 || visited[name] {
			return false
		}
		visited[name] = true
		data, err := e.read(name)
		if err != nil || len(data) == 0 {
			return false
		}
		ext := strings.ToLower(path.Ext(name))
		switch ext {
		case ".xhtml", ".html", ".htm", ".svg":
		default:
			if save(data) == nil {
				return true
			}
			return false
		}
		doc, err := html.Parse(bytes.NewReader(data))
		if err != nil {
			return false
		}
		var walk func(*html.Node) bool
		walk = func(n *html.Node) bool {
			if n.Type == html.ElementNode {
				switch strings.ToLower(n.Data) {
				case "img":
					for _, a := range n.Attr {
						if strings.EqualFold(a.Key, "src") && tryRef(name, a.Val, depth+1) {
							return true
						}
					}
				case "image":
					for _, a := range n.Attr {
						if strings.EqualFold(a.Key, "href") && tryRef(name, a.Val, depth+1) {
							return true
						}
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if walk(c) {
					return true
				}
			}
			return false
		}
		return walk(doc)
	}
	itemPath := func(it opfItem) string { return e.resolve(e.opfDir, it.Href) }

	for _, it := range pkg.Items {
		for _, p := range strings.Fields(it.Properties) {
			if p == "cover-image" && try(itemPath(it.opfItem), 0) {
				return true
			}
		}
	}
	for _, m := range pkg.Meta {
		if !strings.EqualFold(strings.TrimSpace(m.Name), "cover") {
			continue
		}
		v := strings.TrimSpace(m.Content)
		if it, ok := e.manifest[v]; ok {
			if try(itemPath(it), 0) {
				return true
			}
		} else if v != "" && !isExternal(v) {
			if try(e.resolve(e.opfDir, v), 0) {
				return true
			}
		}
	}
	for _, g := range pkg.Guide {
		if strings.EqualFold(g.Type, "cover") && !isExternal(g.Href) {
			if try(e.resolve(e.opfDir, g.Href), 0) {
				return true
			}
		}
	}
	isCoverName := func(s string) bool {
		base := strings.ToLower(strings.TrimSuffix(path.Base(s), path.Ext(s)))
		return base == "cover" || base == "cover-image" || base == "cover_image" || base == "coverimage" ||
			base == "coverpage" || base == "cover-page" || base == "frontcover" || base == "front-cover" || base == "封面"
	}
	// Prefer named images over named cover documents.
	items := append([]manifestItem(nil), pkg.Items...)
	sort.SliceStable(items, func(i, j int) bool {
		return strings.HasPrefix(items[i].MediaType, "image/") && !strings.HasPrefix(items[j].MediaType, "image/")
	})
	for _, it := range items {
		if strings.EqualFold(it.ID, "cover") || strings.EqualFold(it.ID, "cover-image") ||
			isCoverName(e.resolve(e.opfDir, it.Href)) {
			if try(itemPath(it.opfItem), 0) {
				return true
			}
		}
	}
	// Some EPUBs start with an undeclared cover page consisting mostly of an image.
	if len(e.Chapters) > 0 {
		first := e.Chapters[0]
		if data, err := e.read(first.Href); err == nil {
			ext := strings.ToLower(path.Ext(first.Href))
			if strings.HasPrefix(ext, ".jp") || ext == ".png" || ext == ".gif" || ext == ".webp" {
				return try(first.Href, 0)
			}
			if doc, err := html.Parse(bytes.NewReader(data)); err == nil {
				var text strings.Builder
				title := ""
				var walk func(*html.Node)
				walk = func(n *html.Node) {
					if n.Type == html.ElementNode {
						if n.Data == "script" || n.Data == "style" {
							return
						}
						if n.Data == "title" {
							if n.FirstChild != nil {
								title = strings.TrimSpace(n.FirstChild.Data)
							}
							return
						}
					}
					if n.Type == html.TextNode {
						text.WriteString(n.Data)
					}
					for c := n.FirstChild; c != nil; c = c.NextSibling {
						walk(c)
					}
				}
				walk(doc)
				t := strings.ToLower(title)
				if utf8.RuneCountInString(strings.TrimSpace(text.String())) <= 40 || t == "cover" || t == "封面" {
					return try(first.Href, 0)
				}
			}
		}
	}
	return false
}
