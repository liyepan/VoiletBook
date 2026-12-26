package webdav

import (
	"context"
	"fmt"
	"io"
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
		HTTP: &http.Client{
			Timeout: 5 * time.Minute,
		},
	}
}

func (c *Client) resolveURL(relPath string) (string, error) {
	if c.BaseURL == "" {
		return "", fmt.Errorf("WebDAV URL 未配置")
	}
	parsed, err := url.Parse(c.BaseURL)
	if err != nil {
		return "", err
	}
	cleanRel := strings.TrimLeft(relPath, "/")
	segments := []string{}
	if parsed.Path != "" && parsed.Path != "/" {
		for _, s := range strings.Split(strings.Trim(parsed.Path, "/"), "/") {
			if s != "" {
				segments = append(segments, s)
			}
		}
	}
	if c.BaseDir != "" {
		for _, s := range strings.Split(c.BaseDir, "/") {
			if s != "" {
				segments = append(segments, s)
			}
		}
	}
	if cleanRel != "" {
		for _, s := range strings.Split(cleanRel, "/") {
			if s != "" {
				segments = append(segments, s)
			}
		}
	}
	encoded := make([]string, len(segments))
	for i, s := range segments {
		encoded[i] = url.PathEscape(s)
	}
	parsed.Path = "/" + strings.Join(encoded, "/")
	parsed.RawPath = parsed.Path
	return parsed.String(), nil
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
	parts := strings.Split(c.BaseDir, "/")
	parsed, err := url.Parse(c.BaseURL)
	if err != nil {
		return err
	}
	baseSegments := []string{}
	if parsed.Path != "" && parsed.Path != "/" {
		for _, s := range strings.Split(strings.Trim(parsed.Path, "/"), "/") {
			if s != "" {
				baseSegments = append(baseSegments, s)
			}
		}
	}
	cur := append([]string{}, baseSegments...)
	for _, p := range parts {
		if p == "" {
			continue
		}
		cur = append(cur, p)
		encoded := make([]string, len(cur))
		for i, s := range cur {
			encoded[i] = url.PathEscape(s)
		}
		u := *parsed
		u.Path = "/" + strings.Join(encoded, "/") + "/"
		u.RawPath = u.Path
		resp, err := c.doReq(ctx, "MKCOL", u.String(), nil, nil)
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
