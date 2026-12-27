package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/db"
)

// readerBook loads a book for an authenticated reader request.
func (s *Server) readerBook(w http.ResponseWriter, r *http.Request) (*db.User, *db.Book, bool) {
	u, ok := s.requireAuth(w, r)
	if !ok {
		return nil, nil, false
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的书籍 ID")
		return nil, nil, false
	}
	book, err := s.Store.GetBookByID(id, u.ID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "书籍不存在")
		return nil, nil, false
	}
	return u, book, true
}

func (s *Server) fingerprint(book *db.Book) string {
	fp, err := s.Store.BookFingerprint(book.ID)
	if err != nil {
		fp = fmt.Sprintf("%d", book.FileSize)
	}
	return fp
}

// downloadToFile copies a book from WebDAV to a local file.
func (s *Server) downloadToFile(r *http.Request, book *db.Book, dst string) error {
	client, err := s.getWebDAVClient()
	if err != nil {
		return err
	}
	// Independent of the browser request so a disconnect does not abort it.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	resp, err := client.Open(ctx, book.WebDAVPath, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(dst)
		return err
	}
	return f.Close()
}
