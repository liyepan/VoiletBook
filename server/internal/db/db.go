package db

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/auth"
	_ "modernc.org/sqlite"
)

type Store struct {
	DB        *sql.DB
	jwtSecret string
}

type User struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	Email        string `json:"email"`
	PasswordHash string `json:"-"`
	Nickname     string `json:"nickname"`
	AvatarURL    string `json:"avatar_url"`
	Role         string `json:"role"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

type Bookshelf struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	BookCount   int    `json:"book_count"`
	CreatedAt   string `json:"created_at"`
}

type Book struct {
	ID           int64   `json:"id"`
	Title        string  `json:"title"`
	Author       string  `json:"author"`
	Format       string  `json:"format"`
	FileSize     int64   `json:"file_size"`
	WebDAVPath   string  `json:"-"`
	ShelfID      *int64  `json:"shelf_id"`
	ShelfName    string  `json:"shelf_name"`
	UploadedBy   int64   `json:"uploaded_by"`
	IsFavorite   bool    `json:"is_favorite"`
	Progress     float64 `json:"progress"`
	Location     string  `json:"location"`
	CreatedAt    string  `json:"created_at"`
	CoverURL     string  `json:"cover_url,omitempty"`
	CoverPending bool    `json:"cover_pending,omitempty"`
}

type WebDAVConfig struct {
	URL         string `json:"url"`
	Username    string `json:"username"`
	Password    string `json:"-"`
	BaseDir     string `json:"base_dir"`
	Configured  bool   `json:"configured"`
	HasPassword bool   `json:"has_password"`
	UpdatedAt   string `json:"updated_at"`
}

var ErrNotFound = errors.New("not found")
var ErrConflict = errors.New("already exists")

func Open(dbDir, jwtSecret string) (*Store, error) {
	dbPath := filepath.Join(dbDir, "voiletbook.db")
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)", dbPath)
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1) // SQLite single-writer best practice
	if err := sqlDB.Ping(); err != nil {
		sqlDB.Close()
		return nil, err
	}
	s := &Store{DB: sqlDB, jwtSecret: jwtSecret}
	if err := s.migrate(); err != nil {
		sqlDB.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.DB.Close()
}

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS users (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	username TEXT NOT NULL UNIQUE COLLATE NOCASE,
	email TEXT NOT NULL UNIQUE COLLATE NOCASE,
	password_hash TEXT NOT NULL,
	nickname TEXT NOT NULL DEFAULT '',
	avatar_url TEXT NOT NULL DEFAULT '',
	role TEXT NOT NULL DEFAULT 'user',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS bookshelves (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	description TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS books (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	title TEXT NOT NULL,
	author TEXT NOT NULL DEFAULT '',
	format TEXT NOT NULL,
	file_size INTEGER NOT NULL DEFAULT 0,
	webdav_path TEXT NOT NULL,
	shelf_id INTEGER REFERENCES bookshelves(id) ON DELETE SET NULL,
	uploaded_by INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_books_title ON books(title COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS idx_books_shelf ON books(shelf_id);

CREATE TABLE IF NOT EXISTS favorites (
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
	created_at TEXT NOT NULL,
	PRIMARY KEY (user_id, book_id)
);

CREATE TABLE IF NOT EXISTS reading_progress (
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
	location TEXT NOT NULL DEFAULT '',
	progress REAL NOT NULL DEFAULT 0,
	updated_at TEXT NOT NULL,
	PRIMARY KEY (user_id, book_id)
);

CREATE TABLE IF NOT EXISTS webdav_config (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	url TEXT NOT NULL DEFAULT '',
	username TEXT NOT NULL DEFAULT '',
	password_enc TEXT NOT NULL DEFAULT '',
	base_dir TEXT NOT NULL DEFAULT '/VoiletBook',
	updated_at TEXT NOT NULL
);
`
	if _, err := s.DB.Exec(schema); err != nil {
		return err
	}

	// v0.2.2: fingerprint columns used by the server-side WebDAV scanner.
	for _, col := range []string{"webdav_mtime", "webdav_etag"} {
		var n int
		if err := s.DB.QueryRow("SELECT COUNT(*) FROM pragma_table_info('books') WHERE name = ?", col).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := s.DB.Exec("ALTER TABLE books ADD COLUMN " + col + " TEXT NOT NULL DEFAULT ''"); err != nil {
				return err
			}
		}
	}

	if err := s.migrateIndex(); err != nil {
		return err
	}

	// Seed default starter bookshelves only on brand-new database
	var shelfCount int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM bookshelves").Scan(&shelfCount); err == nil && shelfCount == 0 {
		now := nowISO()
		defaults := [][2]string{
			{"默认书架", "通用书籍分类"},
			{"文学经典", "小说、散文与人文社科"},
			{"技术编程", "计算机、工程与参考手册"},
		}
		for _, d := range defaults {
			_, _ = s.DB.Exec("INSERT OR IGNORE INTO bookshelves(name, description, created_at) VALUES(?, ?, ?)", d[0], d[1], now)
		}
	}
	return nil
}

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func (s *Store) EnsureAdmin(username, password, email string) error {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	now := nowISO()
	var id int64
	err = s.DB.QueryRow("SELECT id FROM users WHERE role = 'admin' ORDER BY id ASC LIMIT 1").Scan(&id)
	if err == nil {
		_, err = s.DB.Exec(
			"UPDATE users SET username = ?, email = ?, password_hash = ?, role = 'admin', updated_at = ? WHERE id = ?",
			username, email, hash, now, id,
		)
		return err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	// Check if user with same username or email exists
	err = s.DB.QueryRow("SELECT id FROM users WHERE username = ? OR email = ? LIMIT 1", username, email).Scan(&id)
	if err == nil {
		_, err = s.DB.Exec(
			"UPDATE users SET username = ?, email = ?, password_hash = ?, role = 'admin', updated_at = ? WHERE id = ?",
			username, email, hash, now, id,
		)
		return err
	}
	_, err = s.DB.Exec(
		"INSERT INTO users(username, email, password_hash, nickname, avatar_url, role, created_at, updated_at) VALUES(?, ?, ?, ?, '', 'admin', ?, ?)",
		username, email, hash, "管理员", now, now,
	)
	return err
}

func (s *Store) CreateUser(email, password, nickname, username string) (*User, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" || !strings.Contains(email, "@") {
		return nil, fmt.Errorf("邮箱格式不正确")
	}
	if len(password) < 6 {
		return nil, fmt.Errorf("密码长度至少为 6 位")
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}

	username = strings.TrimSpace(username)
	if username == "" {
		for i := 0; i < 10; i++ {
			cand, err := auth.GenerateRandomUsername()
			if err != nil {
				return nil, err
			}
			taken, err := s.loginIdentifierTaken(cand, 0)
			if err != nil {
				return nil, err
			}
			if !taken {
				username = cand
				break
			}
		}
		if username == "" {
			return nil, fmt.Errorf("无法生成随机用户名")
		}
	} else {
		if err := ValidateUsername(username); err != nil {
			return nil, err
		}
		taken, err := s.loginIdentifierTaken(username, 0)
		if err != nil {
			return nil, err
		}
		if taken {
			return nil, fmt.Errorf("该用户名已被使用，或与其他用户的邮箱重复")
		}
	}
	// The new account's email is also a login identifier.
	var emailAsName int
	_ = s.DB.QueryRow("SELECT COUNT(*) FROM users WHERE username = ?", email).Scan(&emailAsName)
	if emailAsName > 0 {
		return nil, fmt.Errorf("该邮箱与已有用户名重复")
	}
	nickname = strings.TrimSpace(nickname)
	if nickname == "" {
		nickname = username
	}
	now := nowISO()
	res, err := s.DB.Exec(
		"INSERT INTO users(username, email, password_hash, nickname, avatar_url, role, created_at, updated_at) VALUES(?, ?, ?, ?, '', 'user', ?, ?)",
		username, email, hash, nickname, now, now,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrConflict
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetUserByID(id)
}

func (s *Store) GetUserByID(id int64) (*User, error) {
	var u User
	err := s.DB.QueryRow(
		"SELECT id, username, email, password_hash, nickname, avatar_url, role, created_at, updated_at FROM users WHERE id = ?",
		id,
	).Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.Nickname, &u.AvatarURL, &u.Role, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Store) GetUserByIdentifier(identifier string) (*User, error) {
	identifier = strings.TrimSpace(identifier)
	var u User
	err := s.DB.QueryRow(
		"SELECT id, username, email, password_hash, nickname, avatar_url, role, created_at, updated_at FROM users WHERE username = ? OR email = ? LIMIT 1",
		identifier, identifier,
	).Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.Nickname, &u.AvatarURL, &u.Role, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Store) ListUsers() ([]User, error) {
	rows, err := s.DB.Query("SELECT id, username, email, nickname, avatar_url, role, created_at, updated_at FROM users ORDER BY CASE WHEN role = 'admin' THEN 0 ELSE 1 END, id ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.Email, &u.Nickname, &u.AvatarURL, &u.Role, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) SetUserPassword(id int64, password string) error {
	if len(password) < 6 {
		return fmt.Errorf("密码长度至少为 6 位")
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	res, err := s.DB.Exec("UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?", hash, nowISO(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteUser removes an ordinary user; favorites and reading progress cascade.
func (s *Store) DeleteUser(id int64) error {
	res, err := s.DB.Exec("DELETE FROM users WHERE id = ? AND role <> 'admin'", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdateUserProfile(userID int64, nickname string) (*User, error) {
	nickname = strings.TrimSpace(nickname)
	if nickname == "" {
		return nil, fmt.Errorf("昵称不能为空")
	}
	_, err := s.DB.Exec("UPDATE users SET nickname = ?, updated_at = ? WHERE id = ?", nickname, nowISO(), userID)
	if err != nil {
		return nil, err
	}
	return s.GetUserByID(userID)
}

func (s *Store) UpdateUserAvatar(userID int64, avatarURL string) (*User, error) {
	_, err := s.DB.Exec("UPDATE users SET avatar_url = ?, updated_at = ? WHERE id = ?", avatarURL, nowISO(), userID)
	if err != nil {
		return nil, err
	}
	return s.GetUserByID(userID)
}

// --- Bookshelves ---

func (s *Store) ListShelves() ([]Bookshelf, error) {
	rows, err := s.DB.Query(`
		SELECT bs.id, bs.name, bs.description, bs.created_at, COUNT(b.id)
		FROM bookshelves bs
		LEFT JOIN books b ON b.shelf_id = bs.id
		GROUP BY bs.id
		ORDER BY bs.id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Bookshelf{}
	for rows.Next() {
		var sh Bookshelf
		if err := rows.Scan(&sh.ID, &sh.Name, &sh.Description, &sh.CreatedAt, &sh.BookCount); err != nil {
			return nil, err
		}
		out = append(out, sh)
	}
	return out, nil
}

func (s *Store) CreateShelf(name, description string) (*Bookshelf, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("书架名称不能为空")
	}
	now := nowISO()
	res, err := s.DB.Exec("INSERT INTO bookshelves(name, description, created_at) VALUES(?, ?, ?)", name, strings.TrimSpace(description), now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrConflict
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Bookshelf{ID: id, Name: name, Description: strings.TrimSpace(description), BookCount: 0, CreatedAt: now}, nil
}

func (s *Store) UpdateShelf(id int64, name, description string) (*Bookshelf, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("书架名称不能为空")
	}
	res, err := s.DB.Exec("UPDATE bookshelves SET name = ?, description = ? WHERE id = ?", name, strings.TrimSpace(description), id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrConflict
		}
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	var sh Bookshelf
	err = s.DB.QueryRow(`
		SELECT bs.id, bs.name, bs.description, bs.created_at, COUNT(b.id)
		FROM bookshelves bs LEFT JOIN books b ON b.shelf_id = bs.id
		WHERE bs.id = ? GROUP BY bs.id
	`, id).Scan(&sh.ID, &sh.Name, &sh.Description, &sh.CreatedAt, &sh.BookCount)
	if err != nil {
		return nil, err
	}
	return &sh, nil
}

func (s *Store) DeleteShelf(id int64) error {
	res, err := s.DB.Exec("DELETE FROM bookshelves WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Books ---

func (s *Store) CreateBook(title, author, format string, fileSize int64, webdavPath string, shelfID *int64, uploadedBy int64) (*Book, error) {
	now := nowISO()
	res, err := s.DB.Exec(`
		INSERT INTO books(title, author, format, file_size, webdav_path, shelf_id, uploaded_by, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, strings.TrimSpace(title), strings.TrimSpace(author), strings.ToLower(strings.TrimSpace(format)), fileSize, webdavPath, shelfID, uploadedBy, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetBookByID(id, uploadedBy)
}

func (s *Store) GetBookByID(id int64, userID int64) (*Book, error) {
	var b Book
	var shelfID sql.NullInt64
	var shelfName sql.NullString
	var fav int
	var progress sql.NullFloat64
	var location sql.NullString
	err := s.DB.QueryRow(`
		SELECT b.id, b.title, b.author, b.format, b.file_size, b.webdav_path, b.shelf_id,
		       COALESCE(bs.name, ''), b.uploaded_by, b.created_at,
		       CASE WHEN f.book_id IS NOT NULL THEN 1 ELSE 0 END,
		       COALESCE(rp.progress, 0), COALESCE(rp.location, '')
		FROM books b
		LEFT JOIN bookshelves bs ON bs.id = b.shelf_id
		LEFT JOIN favorites f ON f.book_id = b.id AND f.user_id = ?
		LEFT JOIN reading_progress rp ON rp.book_id = b.id AND rp.user_id = ?
		WHERE b.id = ?
	`, userID, userID, id).Scan(
		&b.ID, &b.Title, &b.Author, &b.Format, &b.FileSize, &b.WebDAVPath, &shelfID,
		&shelfName, &b.UploadedBy, &b.CreatedAt, &fav, &progress, &location,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if shelfID.Valid {
		v := shelfID.Int64
		b.ShelfID = &v
	}
	b.ShelfName = shelfName.String
	b.IsFavorite = fav == 1
	b.Progress = progress.Float64
	b.Location = location.String
	return &b, nil
}

type BookFilter struct {
	UserID        int64
	FavoritesOnly bool
	ShelfID       *int64 // nil = all, 0 = uncategorized, >0 = specific shelf
	Query         string
}

func (s *Store) ListBooks(f BookFilter) ([]Book, error) {
	where := []string{"1=1"}
	args := []any{f.UserID, f.UserID}

	if f.FavoritesOnly {
		where = append(where, "f.book_id IS NOT NULL")
	}
	if f.ShelfID != nil {
		if *f.ShelfID == 0 {
			where = append(where, "b.shelf_id IS NULL")
		} else {
			where = append(where, "b.shelf_id = ?")
			args = append(args, *f.ShelfID)
		}
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		where = append(where, "(b.title LIKE ? OR b.author LIKE ?)")
		pat := "%" + q + "%"
		args = append(args, pat, pat)
	}

	query := fmt.Sprintf(`
		SELECT b.id, b.title, b.author, b.format, b.file_size, b.webdav_path, b.shelf_id,
		       COALESCE(bs.name, ''), b.uploaded_by, b.created_at,
		       CASE WHEN f.book_id IS NOT NULL THEN 1 ELSE 0 END,
		       COALESCE(rp.progress, 0), COALESCE(rp.location, '')
		FROM books b
		LEFT JOIN bookshelves bs ON bs.id = b.shelf_id
		LEFT JOIN favorites f ON f.book_id = b.id AND f.user_id = ?
		LEFT JOIN reading_progress rp ON rp.book_id = b.id AND rp.user_id = ?
		WHERE %s
		ORDER BY b.title COLLATE NOCASE ASC, b.id ASC
	`, strings.Join(where, " AND "))

	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Book{}
	for rows.Next() {
		var b Book
		var shelfID sql.NullInt64
		var fav int
		if err := rows.Scan(
			&b.ID, &b.Title, &b.Author, &b.Format, &b.FileSize, &b.WebDAVPath, &shelfID,
			&b.ShelfName, &b.UploadedBy, &b.CreatedAt, &fav, &b.Progress, &b.Location,
		); err != nil {
			return nil, err
		}
		if shelfID.Valid {
			v := shelfID.Int64
			b.ShelfID = &v
		}
		b.IsFavorite = fav == 1
		out = append(out, b)
	}
	return out, nil
}

func (s *Store) DeleteBook(id int64) (string, error) {
	var webdavPath string
	err := s.DB.QueryRow("SELECT webdav_path FROM books WHERE id = ?", id).Scan(&webdavPath)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	_, err = s.DB.Exec("DELETE FROM books WHERE id = ?", id)
	return webdavPath, err
}

func (s *Store) ToggleFavorite(userID, bookID int64) (bool, error) {
	var exists int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM books WHERE id = ?", bookID).Scan(&exists); err != nil || exists == 0 {
		return false, ErrNotFound
	}
	var fav int
	_ = s.DB.QueryRow("SELECT COUNT(*) FROM favorites WHERE user_id = ? AND book_id = ?", userID, bookID).Scan(&fav)
	if fav > 0 {
		_, err := s.DB.Exec("DELETE FROM favorites WHERE user_id = ? AND book_id = ?", userID, bookID)
		return false, err
	}
	_, err := s.DB.Exec("INSERT INTO favorites(user_id, book_id, created_at) VALUES(?, ?, ?)", userID, bookID, nowISO())
	return true, err
}

func (s *Store) SaveReadingProgress(userID, bookID int64, location string, progress float64) error {
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}
	_, err := s.DB.Exec(`
		INSERT INTO reading_progress(user_id, book_id, location, progress, updated_at)
		VALUES(?, ?, ?, ?, ?)
		ON CONFLICT(user_id, book_id) DO UPDATE SET location = excluded.location, progress = excluded.progress, updated_at = excluded.updated_at
	`, userID, bookID, location, progress, nowISO())
	return err
}

// --- WebDAV Config ---

func (s *Store) GetWebDAVConfig() (*WebDAVConfig, error) {
	var cfg WebDAVConfig
	var passEnc string
	err := s.DB.QueryRow("SELECT url, username, password_enc, base_dir, updated_at FROM webdav_config WHERE id = 1").
		Scan(&cfg.URL, &cfg.Username, &passEnc, &cfg.BaseDir, &cfg.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return &WebDAVConfig{BaseDir: "/VoiletBook", Configured: false}, nil
	}
	if err != nil {
		return nil, err
	}
	if passEnc != "" {
		dec, err := auth.DecryptSecret(s.jwtSecret, passEnc)
		if err == nil {
			cfg.Password = dec
			cfg.HasPassword = true
		}
	}
	cfg.Configured = strings.TrimSpace(cfg.URL) != ""
	return &cfg, nil
}

func (s *Store) SaveWebDAVConfig(url, username, password, baseDir string) (*WebDAVConfig, error) {
	url = strings.TrimSpace(url)
	username = strings.TrimSpace(username)
	baseDir = strings.TrimSpace(baseDir)
	if baseDir == "" {
		baseDir = "/VoiletBook"
	}

	existing, _ := s.GetWebDAVConfig()
	finalPass := password
	if finalPass == "" && existing != nil {
		finalPass = existing.Password
	}
	passEnc, err := auth.EncryptSecret(s.jwtSecret, finalPass)
	if err != nil {
		return nil, err
	}
	now := nowISO()
	_, err = s.DB.Exec(`
		INSERT INTO webdav_config(id, url, username, password_enc, base_dir, updated_at)
		VALUES(1, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET url = excluded.url, username = excluded.username,
			password_enc = excluded.password_enc, base_dir = excluded.base_dir, updated_at = excluded.updated_at
	`, url, username, passEnc, baseDir, now)
	if err != nil {
		return nil, err
	}
	return s.GetWebDAVConfig()
}

func (s *Store) Stats() (books int, shelves int, users int) {
	_ = s.DB.QueryRow("SELECT COUNT(*) FROM books").Scan(&books)
	_ = s.DB.QueryRow("SELECT COUNT(*) FROM bookshelves").Scan(&shelves)
	_ = s.DB.QueryRow("SELECT COUNT(*) FROM users").Scan(&users)
	return
}

// --- WebDAV scan index ---

// IndexedBook is the scanner's view of one stored book.
type IndexedBook struct {
	ID         int64
	WebDAVPath string
	Format     string
	FileSize   int64
	MTime      string
	ETag       string
}

// ScannedFile is one supported book file found on WebDAV.
type ScannedFile struct {
	Path    string
	Format  string
	Title   string
	Size    int64
	ModTime string
	ETag    string
}

// ScanResult counts index changes made by one scan.
type ScanResult struct {
	Added   int
	Updated int
	Removed int
	Changed bool
}

func normalizeIndexPath(p string) string {
	return strings.Trim(strings.TrimSpace(p), "/")
}

func (s *Store) ListIndexedBooks() ([]IndexedBook, error) {
	rows, err := s.DB.Query("SELECT id, webdav_path, format, file_size, webdav_mtime, webdav_etag FROM books ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IndexedBook
	for rows.Next() {
		var b IndexedBook
		if err := rows.Scan(&b.ID, &b.WebDAVPath, &b.Format, &b.FileSize, &b.MTime, &b.ETag); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// fileChanged reports whether the remote file differs from the stored fingerprint.
// ETag is preferred when both sides have one, then mtime, then size.
func fileChanged(b IndexedBook, f ScannedFile) bool {
	if b.ETag != "" && f.ETag != "" {
		return b.ETag != f.ETag || b.FileSize != f.Size
	}
	if b.MTime != "" && f.ModTime != "" {
		return b.MTime != f.ModTime || b.FileSize != f.Size
	}
	return b.FileSize != f.Size
}

// ApplyScan reconciles the stored index with a complete WebDAV listing.
// scanStart is when the listing began: books created after that moment are
// never removed, because the listing may predate their upload.
// Existing book IDs, titles, shelves, favorites and progress are preserved.
func (s *Store) ApplyScan(files []ScannedFile, scanStart time.Time) (ScanResult, error) {
	var res ScanResult
	indexed, err := s.ListIndexedBooks()
	if err != nil {
		return res, err
	}
	byPath := map[string]IndexedBook{}
	for _, b := range indexed {
		byPath[normalizeIndexPath(b.WebDAVPath)] = b
	}
	seen := map[string]bool{}
	type upd struct {
		id      int64
		f       ScannedFile
		changed bool
	}
	var updates []upd
	var adds []ScannedFile
	for _, f := range files {
		key := normalizeIndexPath(f.Path)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		b, ok := byPath[key]
		if !ok {
			adds = append(adds, f)
			continue
		}
		if fileChanged(b, f) {
			updates = append(updates, upd{b.ID, f, true})
		} else if b.MTime != f.ModTime || b.ETag != f.ETag {
			// Record fingerprints for books uploaded before scanning existed.
			updates = append(updates, upd{b.ID, f, false})
		}
	}
	type del struct {
		id  int64
		key string
	}
	var dels []del
	for key, b := range byPath {
		if !seen[key] {
			dels = append(dels, del{b.ID, key})
		}
	}
	if len(adds) == 0 && len(updates) == 0 && len(dels) == 0 {
		return res, nil
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	now := nowISO()
	startISO := scanStart.UTC().Format(time.RFC3339)
	for _, f := range adds {
		// Re-check inside the transaction in case an upload inserted it meanwhile.
		var exists int
		if err := tx.QueryRow("SELECT COUNT(*) FROM books WHERE webdav_path = ?", normalizeIndexPath(f.Path)).Scan(&exists); err != nil {
			return res, err
		}
		if exists > 0 {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO books(title, author, format, file_size, webdav_path, shelf_id, uploaded_by, created_at, updated_at, webdav_mtime, webdav_etag)
			VALUES(?, '', ?, ?, ?, NULL, 0, ?, ?, ?, ?)`, f.Title, f.Format, f.Size, normalizeIndexPath(f.Path), now, now, f.ModTime, f.ETag); err != nil {
			return res, err
		}
		res.Added++
	}
	for _, u := range updates {
		if _, err := tx.Exec("UPDATE books SET file_size = ?, webdav_mtime = ?, webdav_etag = ?, updated_at = CASE WHEN ? THEN ? ELSE updated_at END WHERE id = ?",
			u.f.Size, u.f.ModTime, u.f.ETag, u.changed, now, u.id); err != nil {
			return res, err
		}
		if u.changed {
			res.Updated++
		}
	}
	for _, d := range dels {
		r, err := tx.Exec("DELETE FROM books WHERE id = ? AND created_at < ?", d.id, startISO)
		if err != nil {
			return res, err
		}
		if n, _ := r.RowsAffected(); n > 0 {
			res.Removed++
		}
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	res.Changed = res.Added+res.Updated+res.Removed > 0
	return res, nil
}

// BookFingerprint returns a string that changes when the stored file changes.
func (s *Store) BookFingerprint(id int64) (string, error) {
	var size int64
	var mtime, etag, updated string
	err := s.DB.QueryRow("SELECT file_size, webdav_mtime, webdav_etag, updated_at FROM books WHERE id = ?", id).Scan(&size, &mtime, &etag, &updated)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d|%s|%s|%s", size, mtime, etag, updated), nil
}

// --- Book index (v0.4.0) ---

type IndexRecord struct {
	BookID       int64   `json:"book_id"`
	Status       string  `json:"status"`
	Error        string  `json:"error"`
	Format       string  `json:"format"`
	Encoding     string  `json:"encoding"`
	TotalChars   int64   `json:"total_chars"`
	Pages        int     `json:"pages"`
	PageWidth    float64 `json:"page_width"`
	PageHeight   float64 `json:"page_height"`
	TOCJSON      string  `json:"-"`
	ChaptersJSON string  `json:"-"`
	TOCDetected  bool    `json:"toc_detected"`
	UpdatedAt    string  `json:"updated_at"`
}

func (s *Store) migrateIndex() error {
	_, err := s.DB.Exec(`
CREATE TABLE IF NOT EXISTS book_index (
	book_id INTEGER PRIMARY KEY REFERENCES books(id) ON DELETE CASCADE,
	status TEXT NOT NULL DEFAULT 'pending',
	error TEXT NOT NULL DEFAULT '',
	format TEXT NOT NULL DEFAULT '',
	encoding TEXT NOT NULL DEFAULT '',
	total_chars INTEGER NOT NULL DEFAULT 0,
	pages INTEGER NOT NULL DEFAULT 0,
	page_width REAL NOT NULL DEFAULT 0,
	page_height REAL NOT NULL DEFAULT 0,
	toc_json TEXT NOT NULL DEFAULT '',
	chapters_json TEXT NOT NULL DEFAULT '',
	toc_detected INTEGER NOT NULL DEFAULT 0,
	updated_at TEXT NOT NULL DEFAULT ''
);`)
	return err
}

func (s *Store) GetIndex(bookID int64) (*IndexRecord, error) {
	var r IndexRecord
	var det int
	err := s.DB.QueryRow(`SELECT book_id, status, error, format, encoding, total_chars, pages, page_width, page_height, toc_json, chapters_json, toc_detected, updated_at FROM book_index WHERE book_id = ?`, bookID).
		Scan(&r.BookID, &r.Status, &r.Error, &r.Format, &r.Encoding, &r.TotalChars, &r.Pages, &r.PageWidth, &r.PageHeight, &r.TOCJSON, &r.ChaptersJSON, &det, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.TOCDetected = det != 0
	return &r, nil
}

func (s *Store) SetIndexStatus(bookID int64, status, errMsg string) error {
	_, err := s.DB.Exec(`INSERT INTO book_index(book_id, status, error, updated_at) VALUES(?, ?, ?, ?)
		ON CONFLICT(book_id) DO UPDATE SET status = excluded.status, error = excluded.error, updated_at = excluded.updated_at`,
		bookID, status, errMsg, nowISO())
	return err
}

// SaveIndexReady stores metadata of a finished index and marks it ready.
func (s *Store) SaveIndexReady(r *IndexRecord) error {
	det := 0
	if r.TOCDetected {
		det = 1
	}
	_, err := s.DB.Exec(`INSERT INTO book_index(book_id, status, error, format, encoding, total_chars, pages, page_width, page_height, toc_json, chapters_json, toc_detected, updated_at)
		VALUES(?, 'ready', '', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(book_id) DO UPDATE SET status = 'ready', error = '', format = excluded.format, encoding = excluded.encoding,
		total_chars = excluded.total_chars, pages = excluded.pages, page_width = excluded.page_width, page_height = excluded.page_height,
		toc_json = excluded.toc_json, chapters_json = excluded.chapters_json, toc_detected = excluded.toc_detected, updated_at = excluded.updated_at`,
		r.BookID, r.Format, r.Encoding, r.TotalChars, r.Pages, r.PageWidth, r.PageHeight, r.TOCJSON, r.ChaptersJSON, det, nowISO())
	return err
}

// MarkIndexFailed records a failure. If the book already has a usable index
// (keepReady), the status stays ready and only the error is recorded.
func (s *Store) MarkIndexFailed(bookID int64, msg string, keepReady bool) error {
	if keepReady {
		_, err := s.DB.Exec(`UPDATE book_index SET status = 'ready', error = ?, updated_at = ? WHERE book_id = ?`, msg, nowISO(), bookID)
		return err
	}
	return s.SetIndexStatus(bookID, "failed", msg)
}

type BookRef struct {
	ID         int64
	Format     string
	WebDAVPath string
	Title      string
}

func (s *Store) ListBookRefs() ([]BookRef, error) {
	rows, err := s.DB.Query(`SELECT id, format, webdav_path, title FROM books ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BookRef
	for rows.Next() {
		var b BookRef
		if err := rows.Scan(&b.ID, &b.Format, &b.WebDAVPath, &b.Title); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) GetBookRef(id int64) (*BookRef, error) {
	var b BookRef
	err := s.DB.QueryRow(`SELECT id, format, webdav_path, title FROM books WHERE id = ?`, id).Scan(&b.ID, &b.Format, &b.WebDAVPath, &b.Title)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// BooksNeedingIndex returns books without a ready index, and resets
// interrupted "indexing" rows to pending.
func (s *Store) BooksNeedingIndex() ([]int64, error) {
	if _, err := s.DB.Exec(`UPDATE book_index SET status = 'pending' WHERE status = 'indexing'`); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(`SELECT b.id FROM books b LEFT JOIN book_index i ON i.book_id = b.id WHERE i.book_id IS NULL OR i.status <> 'ready' ORDER BY b.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Store) IndexCounts() map[string]int {
	out := map[string]int{"pending": 0, "indexing": 0, "ready": 0, "failed": 0}
	rows, err := s.DB.Query(`SELECT COALESCE(i.status, 'pending'), COUNT(*) FROM books b LEFT JOIN book_index i ON i.book_id = b.id GROUP BY 1`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var n int
		if rows.Scan(&st, &n) == nil {
			out[st] = n
		}
	}
	return out
}

// ValidateUsername checks a trimmed username.
func ValidateUsername(username string) error {
	n := utf8.RuneCountInString(username)
	if n < 2 || n > 32 {
		return fmt.Errorf("用户名长度需为 2 到 32 个字符")
	}
	for _, r := range username {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '.' {
			continue
		}
		return fmt.Errorf("用户名只能包含文字、数字、下划线、短横线和点")
	}
	return nil
}

func (s *Store) loginIdentifierTaken(identifier string, exceptID int64) (bool, error) {
	var n int
	err := s.DB.QueryRow("SELECT COUNT(*) FROM users WHERE (username = ? OR email = ?) AND id != ?", identifier, identifier, exceptID).Scan(&n)
	return n > 0, err
}

// UpdateUsername changes a user's login username. Data is keyed by user id, so progress is kept.
func (s *Store) UpdateUsername(userID int64, username string) (*User, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, fmt.Errorf("用户名不能为空")
	}
	if err := ValidateUsername(username); err != nil {
		return nil, err
	}
	taken, err := s.loginIdentifierTaken(username, userID)
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, fmt.Errorf("该用户名已被使用，或与其他用户的邮箱重复")
	}
	_, err = s.DB.Exec("UPDATE users SET username = ?, updated_at = ? WHERE id = ?", username, nowISO(), userID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, fmt.Errorf("该用户名已被使用")
		}
		return nil, err
	}
	return s.GetUserByID(userID)
}
