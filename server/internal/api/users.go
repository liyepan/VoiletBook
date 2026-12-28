package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/db"
)

// handleRegisterDisabled rejects public self-registration. Since v0.1.1 accounts
// are created by an administrator via /api/admin/users.
func (s *Server) handleRegisterDisabled(w http.ResponseWriter, r *http.Request) {
	writeErr(w, http.StatusForbidden, "公开注册已关闭，请联系管理员创建账号")
}

func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	users, err := s.Store.ListUsers()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (s *Server) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Nickname string `json:"nickname"`
		Username string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	u, err := s.Store.CreateUser(req.Email, req.Password, req.Nickname, req.Username)
	if err != nil {
		if errors.Is(err, db.ErrConflict) {
			writeErr(w, http.StatusConflict, "该邮箱已被使用")
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, u)
}

// adminTargetUser loads the target user and refuses operations on admin accounts,
// whose credentials are controlled by Docker environment variables.
func (s *Server) adminTargetUser(w http.ResponseWriter, r *http.Request) (*db.User, bool) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return nil, false
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的用户 ID")
		return nil, false
	}
	u, err := s.Store.GetUserByID(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return nil, false
	}
	if u.Role == "admin" {
		writeErr(w, http.StatusForbidden, "管理员账号由 Docker 环境变量管理，不能在此修改或删除")
		return nil, false
	}
	return u, true
}

func (s *Server) handleAdminResetPassword(w http.ResponseWriter, r *http.Request) {
	u, ok := s.adminTargetUser(w, r)
	if !ok {
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := s.Store.SetUserPassword(u.ID, req.Password); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	u, ok := s.adminTargetUser(w, r)
	if !ok {
		return
	}
	if err := s.Store.DeleteUser(u.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if strings.HasPrefix(u.AvatarURL, "/api/avatars/") {
		name := filepath.Base(u.AvatarURL)
		if name != "" && name != "." && name != "/" {
			_ = os.Remove(filepath.Join(s.Cfg.DBDir, "avatars", name))
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleAdminUpdateUsername(w http.ResponseWriter, r *http.Request) {
	u, ok := s.adminTargetUser(w, r)
	if !ok {
		return
	}
	var req struct {
		Username string `json:"username"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	updated, err := s.Store.UpdateUsername(u.ID, req.Username)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}
