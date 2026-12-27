package webdav

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

type Client struct {
	BaseURL  string
	Username string
	Password string
	BaseDir  string
	HTTP     *http.Client
}

func NewClient(baseURL, username, password, baseDir string) *Client {
	u := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	d := strings.Trim(strings.TrimSpace(baseDir), "/")
	return &Client{
		BaseURL:  u,
		Username: username,
		Password: password,
		BaseDir:  d,
		// No overall Timeout: it would cap the whole body transfer, and a
		// multi-hundred-MB PDF on a slow link can take longer than 5 minutes.
		// Connection setup is still bounded by the transport timeouts below,
		// and callers pass contexts with deadlines where appropriate.
		HTTP: &http.Client{
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
				TLSHandshakeTimeout:   15 * time.Second,
				ResponseHeaderTimeout: 2 * time.Minute,
				IdleConnTimeout:       90 * time.Second,
				ExpectContinueTimeout: 5 * time.Second,
			},
		},
	}
}

// splitSegments splits a slash-separated path into non-empty segments and
// percent-decodes each segment once. Splitting happens before decoding so an
// encoded slash (%2F) inside a name stays part of that name. A "%%" that is not
// part of a valid escape is kept literally.
func splitSegments(p string) []string {
	var out []string
	for _, s := range strings.Split(p, "/") {
		if s == "" {
			continue
		}
		out = append(out, decodeSegment(s))
	}
	return out
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func unhex(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	default:
		return c - 'A' + 10
	}
}

func decodeSegment(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]) {
			b.WriteByte(unhex(s[i+1])<<4 | unhex(s[i+2]))
			i += 2
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// splitBaseURL separates the "scheme://authority" prefix from the path of a
// configured WebDAV URL. The path is taken from the raw string so that raw
// "?" and "#" characters (which url.Parse would treat as query/fragment
// delimiters) and stray "%" characters are preserved as path characters.
func splitBaseURL(raw string) (prefix string, rawPath string, err error) {
	raw = strings.TrimSpace(raw)
	i := strings.Index(raw, "://")
	if i < 0 {
		return "", "", fmt.Errorf("WebDAV URL 无效: 缺少 http:// 或 https://")
	}
	rest := raw[i+3:]
	j := strings.IndexByte(rest, '/')
	if j < 0 {
		prefix, rawPath = raw, ""
	} else {
		prefix, rawPath = raw[:i+3+j], rest[j:]
	}
	if _, err := url.Parse(prefix + "/"); err != nil {
		return "", "", fmt.Errorf("WebDAV URL 无效: %w", err)
	}
	return prefix, rawPath, nil
}

// buildURL joins the base URL path and extra paths (base dir, relative path),
// encoding every segment exactly once.
func (c *Client) buildURL(extra []string, trailingSlash bool) (string, error) {
	var decoded []string
	for _, e := range extra {
		decoded = append(decoded, splitSegments(e)...)
	}
	return c.buildURLDecoded(decoded, trailingSlash)
}

// buildURLDecoded is like buildURL but takes already-decoded segments, so a
// segment that legitimately contains "/" (from "%2F") is not split again.
func (c *Client) buildURLDecoded(extra []string, trailingSlash bool) (string, error) {
	if c.BaseURL == "" {
		return "", fmt.Errorf("WebDAV URL 未配置")
	}
	prefix, rawPath, err := splitBaseURL(c.BaseURL)
	if err != nil {
		return "", err
	}
	segments := splitSegments(rawPath)
	segments = append(segments, extra...)
	encoded := make([]string, len(segments))
	for i, s := range segments {
		encoded[i] = url.PathEscape(s)
	}
	out := prefix + "/" + strings.Join(encoded, "/")
	if trailingSlash && len(encoded) > 0 {
		out += "/"
	}
	return out, nil
}

func (c *Client) resolveURL(relPath string) (string, error) {
	return c.buildURL([]string{c.BaseDir, relPath}, false)
}

func (c *Client) doReq(ctx context.Context, method, targetURL string, body io.Reader, headers map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, targetURL, body)
	if err != nil {
		return nil, err
	}
	if c.Username != "" || c.Password != "" {
		req.SetBasicAuth(c.Username, c.Password)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return c.HTTP.Do(req)
}

func (c *Client) EnsureBaseDir(ctx context.Context) error {
	if c.BaseDir == "" {
		return nil
	}
	if c.BaseURL == "" {
		return fmt.Errorf("WebDAV URL 未配置")
	}
	parts := splitSegments(c.BaseDir)
	for i := range parts {
		u, err := c.buildURLDecoded(parts[:i+1], true)
		if err != nil {
			return err
		}
		resp, err := c.doReq(ctx, "MKCOL", u, nil, nil)
		if err != nil {
			return err
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		// 201 Created, 405 Method Not Allowed (already exists), 301/302/200/204 OK
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			return fmt.Errorf("WebDAV 认证失败 (HTTP %d)", resp.StatusCode)
		}
	}
	return nil
}

func (c *Client) TestConnection(ctx context.Context) error {
	if c.BaseURL == "" {
		return fmt.Errorf("WebDAV URL 不能为空")
	}
	// First check root with PROPFIND or OPTIONS
	target, err := c.resolveURL("")
	if err != nil {
		return err
	}
	resp, err := c.doReq(ctx, "PROPFIND", target, nil, map[string]string{"Depth": "0"})
	if err != nil {
		return fmt.Errorf("连接 WebDAV 失败: %w", err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()

	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return fmt.Errorf("WebDAV 用户名或密码错误 (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode == 404 && c.BaseDir != "" {
		if err := c.EnsureBaseDir(ctx); err != nil {
			return err
		}
		resp2, err := c.doReq(ctx, "PROPFIND", target, nil, map[string]string{"Depth": "0"})
		if err != nil {
			return fmt.Errorf("创建目录后验证失败: %w", err)
		}
		io.Copy(io.Discard, resp2.Body)
		resp2.Body.Close()
		if resp2.StatusCode >= 200 && resp2.StatusCode < 300 {
			return nil
		}
		return fmt.Errorf("WebDAV 返回异常状态码: HTTP %d", resp2.StatusCode)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return fmt.Errorf("WebDAV 返回异常状态码: HTTP %d", resp.StatusCode)
}

func (c *Client) Upload(ctx context.Context, relPath string, body io.Reader, size int64, contentType string) error {
	if err := c.EnsureBaseDir(ctx); err != nil {
		return err
	}
	dir := path.Dir(strings.TrimLeft(relPath, "/"))
	if dir != "." && dir != "/" && dir != "" {
		subClient := &Client{
			BaseURL:  c.BaseURL,
			Username: c.Username,
			Password: c.Password,
			BaseDir:  strings.Trim(path.Join(c.BaseDir, dir), "/"),
			HTTP:     c.HTTP,
		}
		_ = subClient.EnsureBaseDir(ctx)
	}
	target, err := c.resolveURL(relPath)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target, body)
	if err != nil {
		return err
	}
	if size >= 0 {
		req.ContentLength = size
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.Username != "" || c.Password != "" {
		req.SetBasicAuth(c.Username, c.Password)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("上传到 WebDAV 失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("WebDAV 上传返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}
	return nil
}

func (c *Client) Open(ctx context.Context, relPath string, rangeHeader string) (*http.Response, error) {
	target, err := c.resolveURL(relPath)
	if err != nil {
		return nil, err
	}
	headers := map[string]string{}
	if rangeHeader != "" {
		headers["Range"] = rangeHeader
	}
	resp, err := c.doReq(ctx, http.MethodGet, target, nil, headers)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		defer resp.Body.Close()
		return nil, fmt.Errorf("WebDAV 读取失败: HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

func (c *Client) Delete(ctx context.Context, relPath string) error {
	target, err := c.resolveURL(relPath)
	if err != nil {
		return err
	}
	resp, err := c.doReq(ctx, http.MethodDelete, target, nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("WebDAV 删除失败: HTTP %d", resp.StatusCode)
	}
	return nil
}
