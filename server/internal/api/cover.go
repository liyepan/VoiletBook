package api

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/db"
)

func (s *Server) attachCover(b *db.Book) {
	b.CoverURL = ""
	b.CoverPending = false
	if s.Index != nil && (b.Format == "pdf" || b.Format == "epub") {
		var status string
		if err := s.Store.DB.QueryRow("SELECT status FROM book_index WHERE book_id = ?", b.ID).Scan(&status); err == nil {
			b.CoverPending = status == "pending" || status == "indexing"
		}
	}
	if s.Index == nil || (b.Format != "pdf" && b.Format != "epub") {
		return
	}
	if _, v, ok := s.Index.CoverPath(b.ID); ok {
		b.CoverURL = fmt.Sprintf("/api/books/%d/cover?v=%s", b.ID, v)
	}
}

func (s *Server) handleBookCover(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-cache")
	_, book, ok := s.readerBook(w, r)
	if !ok {
		w.Header().Set("Cache-Control", "no-store")
		return
	}
	if s.Index == nil || (book.Format != "pdf" && book.Format != "epub") {
		http.NotFound(w, r)
		return
	}
	p, v, ok := s.Index.CoverPath(book.ID)
	if !ok {
		w.Header().Set("Cache-Control", "no-store")
		http.NotFound(w, r)
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		w.Header().Set("Cache-Control", "no-store")
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("ETag", strconv.Quote(v))
	http.ServeContent(w, r, "cover.jpg", time.Time{}, bytes.NewReader(data))
}
