package booktext

import (
	"bytes"
	"path"
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Allowlist sanitizer for EPUB chapter HTML. The chapter is parsed into a DOM
// and only known-safe elements and attributes are kept, so tricks such as
// <img/onerror=...>, unquoted javascript: URLs, <form>, <meta refresh> or
// external resources cannot survive.

var allowedTags = map[string]bool{}

func init() {
	for _, t := range strings.Fields("p div span h1 h2 h3 h4 h5 h6 em strong b i u s strike del ins small big sub sup br hr blockquote pre code ul ol li dl dt dd table thead tbody tfoot tr td th caption col colgroup a img figure figcaption section article header footer aside main nav ruby rb rt rp q cite abbr dfn kbd samp var mark time wbr bdi bdo center font hgroup details summary svg image") {
		allowedTags[t] = true
	}
}

// Elements whose content is dropped together with the element.
var dropWithContent = map[string]bool{}

func init() {
	for _, t := range strings.Fields("script style iframe object embed noscript template form textarea select option button input title meta link base head frame frameset applet audio video canvas math dialog portal") {
		dropWithContent[t] = true
	}
}

var allowedAttrs = map[string]bool{}

func init() {
	for _, a := range strings.Fields("id class title lang dir align valign colspan rowspan span start type reversed width height alt abbr scope headers datetime open viewbox preserveaspectratio") {
		allowedAttrs[a] = true
	}
}

var reDangerousCSS = regexp.MustCompile("(?i)(expression|javascript|vbscript|behaviou?r|-moz-binding|@import|url\\s*\\()")

func safeHref(v string) bool {
	v = strings.TrimSpace(v)
	var b strings.Builder
	for _, r := range v {
		if r <= ' ' || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	l := strings.ToLower(b.String())
	if i := strings.IndexAny(l, ":"); i >= 0 {
		scheme := l[:i]
		if strings.ContainsAny(scheme, "/#?") {
			return true
		}
		return scheme == "http" || scheme == "https" || scheme == "mailto"
	}
	return true
}

func isExternal(src string) bool {
	l := strings.ToLower(strings.TrimSpace(src))
	return strings.Contains(l, "://") || strings.HasPrefix(l, "//") || strings.HasPrefix(l, "data:")
}

// SanitizeChapter parses chapter XHTML and returns safe body HTML. Local image
// references are rewritten with rewriteImg(zipPath).
func SanitizeChapter(data []byte, chapterHref string, rewriteImg func(zipPath string) string) string {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return "<p>" + html.EscapeString(string(data)) + "</p>"
	}
	dir := path.Dir(chapterHref)
	var body *html.Node
	var find func(n *html.Node)
	find = func(n *html.Node) {
		if body != nil {
			return
		}
		if n.Type == html.ElementNode && n.Data == "body" {
			body = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(doc)
	if body == nil {
		body = doc
	}
	var buf bytes.Buffer
	for c := body.FirstChild; c != nil; c = c.NextSibling {
		renderSafe(&buf, c, dir, rewriteImg)
	}
	return buf.String()
}

func attrVal(n *html.Node, ns, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key && (ns == "" || a.Namespace == ns || a.Namespace == "") {
			return a.Val, true
		}
	}
	return "", false
}

func renderSafe(buf *bytes.Buffer, n *html.Node, dir string, rewriteImg func(string) string) {
	switch n.Type {
	case html.TextNode:
		buf.WriteString(html.EscapeString(n.Data))
		return
	case html.ElementNode:
	default:
		return
	}
	tag := strings.ToLower(n.Data)
	if dropWithContent[tag] {
		return
	}
	if !allowedTags[tag] {
		// Unknown wrapper: keep its children.
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			renderSafe(buf, c, dir, rewriteImg)
		}
		return
	}
	void := tag == "br" || tag == "hr" || tag == "img" || tag == "wbr" || tag == "col"

	buf.WriteString("<" + tag)
	for _, a := range n.Attr {
		key := strings.ToLower(a.Key)
		if a.Namespace != "" {
			key = a.Namespace + ":" + key
		}
		val := a.Val
		switch {
		case strings.HasPrefix(key, "on"):
			continue
		case key == "style":
			if reDangerousCSS.MatchString(val) {
				continue
			}
		case key == "href" && tag == "a":
			if !safeHref(val) {
				continue
			}
		case key == "src" && tag == "img":
			if isExternal(val) && !strings.HasPrefix(strings.ToLower(strings.TrimSpace(val)), "data:image/") {
				continue
			}
			if !isExternal(val) {
				val = rewriteImg(resolveIn(dir, val))
			}
		case key == "href" && tag == "image", key == "xlink:href" && tag == "image":
			if isExternal(val) {
				continue
			}
			val = rewriteImg(resolveIn(dir, val))
			key = "href"
		case key == "src" || key == "href" || key == "xlink:href" || key == "srcset" || key == "poster" || key == "background" || key == "action" || key == "formaction" || key == "data":
			continue
		case allowedAttrs[key]:
		default:
			continue
		}
		buf.WriteString(" " + key + "=\"" + html.EscapeString(val) + "\"")
	}
	if tag == "a" {
		buf.WriteString(" rel=\"noopener noreferrer\"")
	}
	buf.WriteString(">")
	if void {
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		renderSafe(buf, c, dir, rewriteImg)
	}
	buf.WriteString("</" + tag + ">")
}

// SanitizeSVG removes scripts, event handlers, foreignObject and external
// references from an SVG resource so it is safe to serve on the app origin.
func SanitizeSVG(data []byte) []byte {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	var svg *html.Node
	var find func(n *html.Node)
	find = func(n *html.Node) {
		if svg != nil {
			return
		}
		if n.Type == html.ElementNode && n.DataAtom == atom.Svg {
			svg = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(doc)
	if svg == nil {
		return nil
	}
	cleanSVG(svg)
	var buf bytes.Buffer
	_ = html.Render(&buf, svg)
	return buf.Bytes()
}

func cleanSVG(n *html.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		if c.Type == html.ElementNode {
			t := strings.ToLower(c.Data)
			if t == "script" || t == "foreignobject" || t == "iframe" || t == "embed" || t == "object" || strings.HasPrefix(t, "animate") || t == "set" || t == "handler" {
				n.RemoveChild(c)
				c = next
				continue
			}
		}
		cleanSVG(c)
		c = next
	}
	if n.Type != html.ElementNode {
		return
	}
	attrs := n.Attr[:0]
	for _, a := range n.Attr {
		k := strings.ToLower(a.Key)
		if strings.HasPrefix(k, "on") {
			continue
		}
		if k == "href" {
			v := strings.ToLower(strings.TrimSpace(a.Val))
			if !(strings.HasPrefix(v, "#") || strings.HasPrefix(v, "data:image/")) {
				continue
			}
		}
		if k == "style" && reDangerousCSS.MatchString(a.Val) {
			continue
		}
		attrs = append(attrs, a)
	}
	n.Attr = attrs
}
