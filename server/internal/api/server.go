package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/auth"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/config"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/db"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/indexer"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/pdfpages"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/webdav"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

const AppVersion = "0.6.1"

type Server struct {
	Cfg   *config.Config
	Store *db.Store
	WebFS fs.FS
	mux   *http.ServeMux

	PDF *pdfpages.Manager

	Index *indexer.Indexer
}

func NewServer(cfg *config.Config, store *db.Store, webFS fs.FS) *Server {
	s := &Server{
		Cfg:   cfg,
		Store: store,
		WebFS: webFS,
		mux:   http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.corsMiddleware(s.mux)
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) registerRoutes() {
	// Health & System
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/system/info", s.handleSystemInfo)

	// Auth & Profile
	s.mux.HandleFunc("POST /api/auth/register", s.handleRegisterDisabled) // public registration disabled since v0.1.1
	s.mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	s.mux.HandleFunc("GET /api/auth/me", s.handleMe)
	s.mux.HandleFunc("PUT /api/me/profile", s.handleUpdateProfile)
	s.mux.HandleFunc("POST /api/me/avatar", s.handleUploadAvatar)
	s.mux.HandleFunc("GET /api/avatars/{filename}", s.handleServeAvatar)

	// Bookshelves
	s.mux.HandleFunc("GET /api/shelves", s.handleListShelves)
	s.mux.HandleFunc("POST /api/shelves", s.handleCreateShelf)
	s.mux.HandleFunc("PUT /api/shelves/{id}", s.handleUpdateShelf)
	s.mux.HandleFunc("DELETE /api/shelves/{id}", s.handleDeleteShelf)

	// Books
	s.mux.HandleFunc("GET /api/books", s.handleListBooks)
	s.mux.HandleFunc("POST /api/books/upload", s.handleUploadBook)
	s.mux.HandleFunc("GET /api/books/{id}", s.handleGetBook)
	s.mux.HandleFunc("GET /api/books/{id}/cover", s.handleBookCover)
	s.mux.HandleFunc("DELETE /api/books/{id}", s.handleDeleteBook)
	s.mux.HandleFunc("POST /api/books/{id}/favorite", s.handleToggleFavorite)
	s.mux.HandleFunc("GET /api/books/{id}/content", s.handleBookContent)
	s.mux.HandleFunc("GET /api/books/{id}/text", s.handleBookText)
	s.mux.HandleFunc("GET /api/books/{id}/progress", s.handleGetProgress)

	// Unified reader (authenticated)
	s.mux.HandleFunc("GET /api/reader/{id}", s.handleReaderManifest)
	s.mux.HandleFunc("GET /api/reader/{id}/text", s.handleReaderText)
	s.mux.HandleFunc("GET /api/reader/{id}/epub/chapter/{n}", s.handleReaderEpubChapter)
	s.mux.HandleFunc("GET /api/reader/{id}/epub/res/{path...}", s.handleReaderEpubResource)
	s.mux.HandleFunc("GET /api/reader/{id}/pdf/page/{n}", s.handleReaderPDFPage)
	s.mux.HandleFunc("PUT /api/books/{id}/progress", s.handleSaveProgress)

	// User management (admin only)
	s.mux.HandleFunc("GET /api/admin/users", s.handleAdminListUsers)
	s.mux.HandleFunc("POST /api/admin/users", s.handleAdminCreateUser)
	s.mux.HandleFunc("PUT /api/admin/users/{id}/password", s.handleAdminResetPassword)
	s.mux.HandleFunc("PUT /api/admin/users/{id}/username", s.handleAdminUpdateUsername)
	s.mux.HandleFunc("DELETE /api/admin/users/{id}", s.handleAdminDeleteUser)

	// WebDAV Settings (admin only)
	s.mux.HandleFunc("GET /api/settings/webdav", s.handleGetWebDAV)
	s.mux.HandleFunc("PUT /api/settings/webdav", s.handleSaveWebDAV)
	s.mux.HandleFunc("POST /api/settings/webdav/test", s.handleTestWebDAV)
	s.mux.HandleFunc("POST /api/settings/index/rebuild", s.handleRebuildIndex)
	s.mux.HandleFunc("GET /api/settings/index", s.handleIndexStatus)
	s.mux.HandleFunc("GET /api/books/{id}/index", s.handleBookIndex)

	// Built-in Web Readers (EPUB / PDF)
	s.mux.HandleFunc("GET /reader/epub/{id}", s.handleEpubReaderPage)
	s.mux.HandleFunc("GET /reader/pdf/{id}", s.handlePdfReaderPage)

	// Static Compose Multiplatform Web UI + reader vendor assets
	s.mux.HandleFunc("/", s.handleStatic)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) currentClaims(r *http.Request) *auth.Claims {
	tokenStr := ""
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		tokenStr = strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	} else if q := strings.TrimSpace(r.URL.Query().Get("token")); q != "" {
		tokenStr = q
	}
	if tokenStr == "" {
		return nil
	}
	claims, err := auth.ParseToken(s.Cfg.JWTSecret, tokenStr)
	if err != nil {
		return nil
	}
	return claims
}

func (s *Server) requireAuth(w http.ResponseWriter, r *http.Request) (*db.User, bool) {
	claims := s.currentClaims(r)
	if claims == nil {
		writeErr(w, http.StatusUnauthorized, "请先登录")
		return nil, false
	}
	u, err := s.Store.GetUserByID(claims.UserID)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "登录已失效，请重新登录")
		return nil, false
	}
	return u, true
}

func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) (*db.User, bool) {
	u, ok := s.requireAuth(w, r)
	if !ok {
		return nil, false
	}
	if u.Role != "admin" {
		writeErr(w, http.StatusForbidden, "仅管理员可执行此操作")
		return nil, false
	}
	return u, true
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "version": AppVersion})
}

func (s *Server) handleSystemInfo(w http.ResponseWriter, r *http.Request) {
	books, shelves, users := s.Store.Stats()
	wd, _ := s.Store.GetWebDAVConfig()
	configured := wd != nil && wd.Configured
	writeJSON(w, http.StatusOK, map[string]any{
		"version":           AppVersion,
		"total_books":       books,
		"total_shelves":     shelves,
		"total_users":       users,
		"webdav_configured": configured,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Identifier string `json:"identifier"`
		Password   string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if strings.TrimSpace(req.Identifier) == "" || req.Password == "" {
		writeErr(w, http.StatusBadRequest, "请输入用户名/邮箱和密码")
		return
	}
	u, err := s.Store.GetUserByIdentifier(req.Identifier)
	if err != nil || !auth.CheckPassword(u.PasswordHash, req.Password) {
		writeErr(w, http.StatusUnauthorized, "用户名/邮箱或密码错误")
		return
	}
	token, err := auth.GenerateToken(s.Cfg.JWTSecret, u.ID, u.Username, u.Role)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成登录凭证失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"user":  u,
	})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	var req struct {
		Nickname string  `json:"nickname"`
		Username *string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if req.Username != nil && strings.TrimSpace(*req.Username) != u.Username {
		writeErr(w, http.StatusForbidden, "不能修改自己的用户名，请联系管理员")
		return
	}
	updated, err := s.Store.UpdateUserProfile(u.ID, req.Nickname)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleUploadAvatar(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20) // 5MB max
	if err := r.ParseMultipartForm(5 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "头像文件过大（最大 5MB）")
		return
	}
	file, header, err := r.FormFile("avatar")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "未选择头像文件")
		return
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
	default:
		writeErr(w, http.StatusBadRequest, "仅支持 PNG、JPG、WEBP、GIF 格式头像")
		return
	}

	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	filename := fmt.Sprintf("u%d_%s%s", u.ID, hex.EncodeToString(buf), ext)
	dstPath := filepath.Join(s.Cfg.DBDir, "avatars", filename)

	dst, err := os.Create(dstPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "保存头像失败")
		return
	}
	if _, err := io.Copy(dst, file); err != nil {
		dst.Close()
		os.Remove(dstPath)
		writeErr(w, http.StatusInternalServerError, "写入头像失败")
		return
	}
	dst.Close()

	// Delete previous avatar file if any
	if strings.HasPrefix(u.AvatarURL, "/api/avatars/") {
		oldName := filepath.Base(u.AvatarURL)
		if oldName != "" && oldName != "." && oldName != "/" {
			_ = os.Remove(filepath.Join(s.Cfg.DBDir, "avatars", oldName))
		}
	}

	updated, err := s.Store.UpdateUserAvatar(u.ID, "/api/avatars/"+filename)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "更新用户头像失败")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleServeAvatar(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.PathValue("filename"))
	if name == "" || name == "." || name == "/" || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(s.Cfg.DBDir, "avatars", name)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFile(w, r, full)
}

// --- Bookshelves ---

func (s *Server) handleListShelves(w http.ResponseWriter, r *http.Request) {
	shelves, err := s.Store.ListShelves()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, shelves)
}

func (s *Server) handleCreateShelf(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	sh, err := s.Store.CreateShelf(req.Name, req.Description)
	if err != nil {
		if errors.Is(err, db.ErrConflict) {
			writeErr(w, http.StatusConflict, "书架名称已存在")
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, sh)
}

func (s *Server) handleUpdateShelf(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的书架 ID")
		return
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	sh, err := s.Store.UpdateShelf(id, req.Name, req.Description)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "书架不存在")
			return
		}
		if errors.Is(err, db.ErrConflict) {
			writeErr(w, http.StatusConflict, "书架名称已存在")
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sh)
}

func (s *Server) handleDeleteShelf(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的书架 ID")
		return
	}
	if err := s.Store.DeleteShelf(id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "书架不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// --- Books ---

func (s *Server) getWebDAVClient() (*webdav.Client, error) {
	cfg, err := s.Store.GetWebDAVConfig()
	if err != nil {
		return nil, err
	}
	if !cfg.Configured {
		return nil, fmt.Errorf("请先在「设置」中配置 WebDAV 存储服务")
	}
	return webdav.NewClient(cfg.URL, cfg.Username, cfg.Password, cfg.BaseDir), nil
}

func (s *Server) handleListBooks(w http.ResponseWriter, r *http.Request) {
	var userID int64
	if claims := s.currentClaims(r); claims != nil {
		userID = claims.UserID
	}
	f := db.BookFilter{
		UserID:        userID,
		FavoritesOnly: r.URL.Query().Get("favorites") == "1" || r.URL.Query().Get("favorites") == "true",
		Query:         r.URL.Query().Get("q"),
	}
	if shStr := strings.TrimSpace(r.URL.Query().Get("shelf_id")); shStr != "" {
		if shID, err := strconv.ParseInt(shStr, 10, 64); err == nil {
			f.ShelfID = &shID
		}
	}
	books, err := s.Store.ListBooks(f)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	for i := range books {
		s.attachCover(&books[i])
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, books)
}

func (s *Server) handleGetBook(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的书籍 ID")
		return
	}
	var userID int64
	if claims := s.currentClaims(r); claims != nil {
		userID = claims.UserID
	}
	b, err := s.Store.GetBookByID(id, userID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "书籍不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.attachCover(b)
	writeJSON(w, http.StatusOK, b)
}

const (
	// maxUploadBytes is the per-file upload limit (2 GiB).
	maxUploadBytes = int64(2) << 30
)

func (s *Server) handleUploadBook(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireAdmin(w, r)
	if !ok {
		return
	}
	wdClient, err := s.getWebDAVClient()
	if err != nil {
		writeErr(w, http.StatusPreconditionFailed, err.Error())
		return
	}

	// Stream the multipart body part by part: the file is spooled to a temp
	// file on disk (never buffered whole in memory) and then streamed to WebDAV.
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+(1<<20))
	mr, err := r.MultipartReader()
	if err != nil {
		writeErr(w, http.StatusBadRequest, "文件解析失败")
		return
	}
	tmpDir := filepath.Join(s.Cfg.DBDir, "tmp")
	_ = os.MkdirAll(tmpDir, 0o755)

	var filename, title, author, shelfStr string
	var tmp *os.File
	var size int64
	defer func() {
		if tmp != nil {
			name := tmp.Name()
			tmp.Close()
			os.Remove(name)
		}
	}()
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			var mbe *http.MaxBytesError
			if errors.As(err, &mbe) {
				writeErr(w, http.StatusRequestEntityTooLarge, "文件超过 2GB 上传限制")
				return
			}
			writeErr(w, http.StatusBadRequest, "文件解析失败")
			return
		}
		switch part.FormName() {
		case "file":
			filename = part.FileName()
			tmp, err = os.CreateTemp(tmpDir, "upload-*")
			if err != nil {
				part.Close()
				writeErr(w, http.StatusInternalServerError, "无法创建临时文件")
				return
			}
			size, err = io.Copy(tmp, io.LimitReader(part, maxUploadBytes+1))
			part.Close()
			if err != nil {
				var mbe *http.MaxBytesError
				if errors.As(err, &mbe) || size > maxUploadBytes {
					writeErr(w, http.StatusRequestEntityTooLarge, "文件超过 2GB 上传限制")
					return
				}
				writeErr(w, http.StatusBadRequest, "读取上传文件失败")
				return
			}
			if size > maxUploadBytes {
				writeErr(w, http.StatusRequestEntityTooLarge, "文件超过 2GB 上传限制")
				return
			}
		default:
			b, _ := io.ReadAll(io.LimitReader(part, 64<<10))
			part.Close()
			switch part.FormName() {
			case "title":
				title = string(b)
			case "author":
				author = string(b)
			case "shelf_id":
				shelfStr = string(b)
			}
		}
	}
	if tmp == nil || filename == "" {
		writeErr(w, http.StatusBadRequest, "请选择要上传的电子书文件")
		return
	}

	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))
	switch ext {
	case "pdf", "epub", "txt", "mobi", "azw3", "md":
	default:
		writeErr(w, http.StatusBadRequest, "暂不支持该格式，仅支持 PDF、EPUB、TXT、MD、MOBI、AZW3")
		return
	}

	title = strings.TrimSpace(title)
	if title == "" {
		base := filepath.Base(filename)
		title = strings.TrimSuffix(base, filepath.Ext(base))
	}
	author = strings.TrimSpace(author)

	var shelfID *int64
	if shStr := strings.TrimSpace(shelfStr); shStr != "" && shStr != "0" {
		if sid, err := strconv.ParseInt(shStr, 10, 64); err == nil && sid > 0 {
			shelfID = &sid
		}
	}

	randBuf := make([]byte, 16)
	_, _ = rand.Read(randBuf)
	safeFile := fmt.Sprintf("books/%s.%s", hex.EncodeToString(randBuf), ext)

	contentType := mime.TypeByExtension("." + ext)
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		writeErr(w, http.StatusInternalServerError, "读取临时文件失败")
		return
	}
	// Upload directly to WebDAV
	if err := wdClient.Upload(r.Context(), safeFile, tmp, size, contentType); err != nil {
		log.Printf("[ERROR] WebDAV upload failed: %v", err)
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}

	book, err := s.Store.CreateBook(title, author, ext, size, safeFile, shelfID, u.ID)
	if err != nil {
		_ = wdClient.Delete(context.Background(), safeFile)
		writeErr(w, http.StatusInternalServerError, "保存书籍元数据失败: "+err.Error())
		return
	}
	// Index the book in the background from the local upload file, so the
	// upload response does not wait and opening later does not need WebDAV.
	if s.Index != nil {
		_ = tmp.Close()
		_ = s.Store.SetIndexStatus(book.ID, "pending", "")
		if err := s.Index.KeepSource(book.ID, tmp.Name()); err != nil {
			log.Printf("[WARN] keeping upload for indexing failed: %v", err)
		}
		s.Index.Enqueue(book.ID, false)
	}
	writeJSON(w, http.StatusCreated, book)
}

func (s *Server) handleDeleteBook(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的书籍 ID")
		return
	}
	wdPath, err := s.Store.DeleteBook(id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "书籍不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.Index != nil {
		s.Index.Remove(id)
	}
	if s.PDF != nil {
		s.PDF.RemoveBook(id)
	}
	// Best-effort delete on WebDAV
	if wdClient, err := s.getWebDAVClient(); err == nil && wdPath != "" {
		if delErr := wdClient.Delete(r.Context(), wdPath); delErr != nil {
			log.Printf("[WARN] WebDAV delete %s failed: %v", wdPath, delErr)
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleToggleFavorite(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的书籍 ID")
		return
	}
	isFav, err := s.Store.ToggleFavorite(u.ID, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "书籍不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"is_favorite": isFav})
}

func (s *Server) handleBookContent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的书籍 ID")
		return
	}
	u, authed := s.requireAuth(w, r)
	if !authed {
		return
	}
	userID := u.ID
	book, err := s.Store.GetBookByID(id, userID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "书籍不存在")
		return
	}
	wdClient, err := s.getWebDAVClient()
	if err != nil {
		writeErr(w, http.StatusPreconditionFailed, err.Error())
		return
	}
	resp, err := wdClient.Open(r.Context(), book.WebDAVPath, r.Header.Get("Range"))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	defer resp.Body.Close()

	ct := map[string]string{
		"pdf":  "application/pdf",
		"epub": "application/epub+zip",
		"txt":  "text/plain; charset=utf-8",
		"md":   "text/markdown; charset=utf-8",
	}[book.Format]
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		w.Header().Set("Content-Length", cl)
	}
	if cr := resp.Header.Get("Content-Range"); cr != "" {
		w.Header().Set("Content-Range", cr)
	}
	if ar := resp.Header.Get("Accept-Ranges"); ar != "" {
		w.Header().Set("Accept-Ranges", ar)
	}
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", book.Title+"."+book.Format))
	} else {
		w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", book.Title+"."+book.Format))
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (s *Server) handleBookText(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的书籍 ID")
		return
	}
	u, authed := s.requireAuth(w, r)
	if !authed {
		return
	}
	userID := u.ID
	book, err := s.Store.GetBookByID(id, userID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "书籍不存在")
		return
	}
	wdClient, err := s.getWebDAVClient()
	if err != nil {
		writeErr(w, http.StatusPreconditionFailed, err.Error())
		return
	}
	resp, err := wdClient.Open(r.Context(), book.WebDAVPath, "")
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	defer resp.Body.Close()

	// Read up to 20MB for text display
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "读取文本失败")
		return
	}
	// Strip UTF-8 BOM if present
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})

	var text string
	if utf8.Valid(raw) {
		text = string(raw)
	} else {
		// Decode GB18030 / GBK for Chinese TXT files
		decoded, _, decErr := transform.Bytes(simplifiedchinese.GB18030.NewDecoder(), raw)
		if decErr == nil {
			text = string(decoded)
		} else {
			text = string(raw)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"book":     book,
		"content":  text,
		"progress": book.Progress,
		"location": book.Location,
	})
}

func (s *Server) handleGetProgress(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的书籍 ID")
		return
	}
	b, err := s.Store.GetBookByID(id, u.ID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "书籍不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"progress": b.Progress,
		"location": b.Location,
	})
}

func (s *Server) handleSaveProgress(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的书籍 ID")
		return
	}
	var req struct {
		Location string  `json:"location"`
		Progress float64 `json:"progress"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := s.Store.SaveReadingProgress(u.ID, id, req.Location, req.Progress); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"saved": true})
}

// --- WebDAV Settings ---

func (s *Server) handleGetWebDAV(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	cfg, err := s.Store.GetWebDAVConfig()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleSaveWebDAV(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	var req struct {
		URL      string `json:"url"`
		Username string `json:"username"`
		Password string `json:"password"`
		BaseDir  string `json:"base_dir"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	cfg, err := s.Store.SaveWebDAVConfig(req.URL, req.Username, req.Password, req.BaseDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleTestWebDAV(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	var req struct {
		URL      string `json:"url"`
		Username string `json:"username"`
		Password string `json:"password"`
		BaseDir  string `json:"base_dir"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	saved, _ := s.Store.GetWebDAVConfig()
	u := strings.TrimSpace(req.URL)
	user := strings.TrimSpace(req.Username)
	pass := req.Password
	dir := strings.TrimSpace(req.BaseDir)
	if u == "" && saved != nil {
		u = saved.URL
	}
	if user == "" && saved != nil {
		user = saved.Username
	}
	if pass == "" && saved != nil {
		pass = saved.Password
	}
	if dir == "" && saved != nil {
		dir = saved.BaseDir
	}

	client := webdav.NewClient(u, user, pass, dir)
	if err := client.TestConnection(r.Context()); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "WebDAV 连接成功，目录可读写"})
}
