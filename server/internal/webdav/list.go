package webdav

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/url"
	"path"
	"strconv"
	"strings"
)

// RemoteFile describes one file found under the configured base directory.
// Path is relative to the base directory and uses decoded segment names,
// matching the webdav_path stored for uploaded books (e.g. "books/abc.txt").
type RemoteFile struct {
	Path    string
	Size    int64
	ModTime string
	ETag    string
}

type davMultistatus struct {
	XMLName   xml.Name      `xml:"multistatus"`
	Responses []davResponse `xml:"response"`
}

type davResponse struct {
	Href     string        `xml:"href"`
	Propstat []davPropstat `xml:"propstat"`
	Status   string        `xml:"status"`
}

type davPropstat struct {
	Prop struct {
		ResourceType struct {
			Collection *struct{} `xml:"collection"`
		} `xml:"resourcetype"`
		ContentLength string `xml:"getcontentlength"`
		LastModified  string `xml:"getlastmodified"`
		ETag          string `xml:"getetag"`
	} `xml:"prop"`
	Status string `xml:"status"`
}

const propfindBody = `<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/><d:getcontentlength/><d:getlastmodified/><d:getetag/></d:prop></d:propfind>`

func statusCode(s string) int {
	// "HTTP/1.1 200 OK"
	parts := strings.Fields(s)
	if len(parts) >= 2 {
		if n, err := strconv.Atoi(parts[1]); err == nil {
			return n
		}
	}
	return 0
}

// hrefSegments converts an href from a PROPFIND response (absolute URL or
// absolute/relative path, percent-encoded) into decoded path segments.
func hrefSegments(href string) ([]string, error) {
	href = strings.TrimSpace(href)
	if href == "" {
		return nil, fmt.Errorf("empty href")
	}
	p := href
	if i := strings.Index(href, "://"); i >= 0 {
		rest := href[i+3:]
		j := strings.IndexByte(rest, '/')
		if j < 0 {
			p = "/"
		} else {
			p = rest[j:]
		}
	}
	if i := strings.IndexAny(p, "?#"); i >= 0 && !strings.Contains(p[:i], "%") {
		// Query/fragment delimiters are not expected in DAV hrefs; keep as-is otherwise.
	}
	segs := []string{}
	for _, s := range strings.Split(p, "/") {
		if s == "" {
			continue
		}
		d, err := url.PathUnescape(s)
		if err != nil {
			d = decodeSegment(s)
		}
		segs = append(segs, d)
	}
	return segs, nil
}

func hasPrefixSegments(segs, prefix []string) bool {
	if len(segs) < len(prefix) {
		return false
	}
	for i := range prefix {
		if segs[i] != prefix[i] {
			return false
		}
	}
	return true
}

type davEntry struct {
	segs  []string
	isDir bool
	file  RemoteFile
}

func (c *Client) propfindDir(ctx context.Context, relDir string) ([]davEntry, error) {
	target, err := c.resolveURL(relDir)
	if err != nil {
		return nil, err
	}
	resp, err := c.doReq(ctx, "PROPFIND", target, strings.NewReader(propfindBody), map[string]string{
		"Depth":        "1",
		"Content-Type": "application/xml; charset=utf-8",
	})
	if err != nil {
		return nil, fmt.Errorf("PROPFIND %s: %w", relDir, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 207 {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("PROPFIND %s 返回 HTTP %d", relDir, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("读取 PROPFIND %s 响应失败: %w", relDir, err)
	}
	var ms davMultistatus
	if err := xml.Unmarshal(data, &ms); err != nil {
		return nil, fmt.Errorf("解析 PROPFIND %s 响应失败: %w", relDir, err)
	}
	if len(ms.Responses) == 0 {
		return nil, fmt.Errorf("PROPFIND %s 响应中没有任何条目", relDir)
	}
	out := make([]davEntry, 0, len(ms.Responses))
	for _, r := range ms.Responses {
		segs, err := hrefSegments(r.Href)
		if err != nil {
			return nil, fmt.Errorf("PROPFIND %s 响应包含无效 href: %w", relDir, err)
		}
		e := davEntry{segs: segs}
		ok := false
		if r.Status != "" {
			if code := statusCode(r.Status); code < 200 || code >= 300 {
				return nil, fmt.Errorf("PROPFIND %s 条目 %s 状态异常: %s", relDir, r.Href, r.Status)
			}
		}
		for _, ps := range r.Propstat {
			code := statusCode(ps.Status)
			if ps.Status != "" && (code < 200 || code >= 300) {
				continue
			}
			ok = true
			if ps.Prop.ResourceType.Collection != nil {
				e.isDir = true
			}
			if n, err := strconv.ParseInt(strings.TrimSpace(ps.Prop.ContentLength), 10, 64); err == nil {
				e.file.Size = n
			}
			if v := strings.TrimSpace(ps.Prop.LastModified); v != "" {
				e.file.ModTime = v
			}
			if v := strings.TrimSpace(ps.Prop.ETag); v != "" {
				e.file.ETag = v
			}
		}
		if !ok {
			return nil, fmt.Errorf("PROPFIND %s 条目 %s 没有可用属性", relDir, r.Href)
		}
		if strings.HasSuffix(strings.TrimSpace(r.Href), "/") {
			e.isDir = true
		}
		out = append(out, e)
	}
	return out, nil
}

// ListFiles recursively lists every file under the configured base directory.
// Any error (network, auth, 404, malformed or partial response) aborts the
// whole listing and returns an error, so callers never act on partial data.
func (c *Client) ListFiles(ctx context.Context) ([]RemoteFile, error) {
	if c.BaseURL == "" {
		return nil, fmt.Errorf("WebDAV URL 未配置")
	}
	var files []RemoteFile
	visited := map[string]bool{}
	var walk func(relDir string, depth int) error
	walk = func(relDir string, depth int) error {
		if depth > 64 {
			return fmt.Errorf("目录层级过深: %s", relDir)
		}
		entries, err := c.propfindDir(ctx, relDir)
		if err != nil {
			return err
		}
		// The directory itself is the entry whose children share its prefix.
		// Identify it as the shortest entry that is a directory.
		selfIdx := -1
		for i, e := range entries {
			if e.isDir && (selfIdx < 0 || len(e.segs) < len(entries[selfIdx].segs)) {
				selfIdx = i
			}
		}
		if selfIdx < 0 {
			return fmt.Errorf("PROPFIND %s 响应中没有目录自身", relDir)
		}
		self := entries[selfIdx].segs
		key := strings.Join(self, "/")
		if visited[key] {
			return nil
		}
		visited[key] = true
		for i, e := range entries {
			if i == selfIdx {
				continue
			}
			if !hasPrefixSegments(e.segs, self) || len(e.segs) != len(self)+1 {
				// Some servers include deeper entries; ignore anything that is
				// not a direct child, it will be reached through recursion.
				if hasPrefixSegments(e.segs, self) && len(e.segs) > len(self)+1 {
					continue
				}
				return fmt.Errorf("PROPFIND %s 响应包含目录之外的条目", relDir)
			}
			name := e.segs[len(e.segs)-1]
			childRel := path.Join(relDir, name)
			if relDir == "" {
				childRel = name
			}
			if e.isDir {
				if err := walk(childRel, depth+1); err != nil {
					return err
				}
				continue
			}
			f := e.file
			f.Path = childRel
			files = append(files, f)
		}
		return nil
	}
	if err := walk("", 0); err != nil {
		return nil, err
	}
	return files, nil
}
