// Package scanner keeps the SQLite book index in sync with the configured
// WebDAV directory. All WebDAV traversal happens here on the server, in the
// background; API handlers that list books only read SQLite.
package scanner

import (
	"context"
	"log"
	"path"
	"strings"
	"sync"
	"time"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/db"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/webdav"
)

var supported = map[string]bool{"pdf": true, "epub": true, "txt": true, "md": true, "mobi": true, "azw3": true}

type Scanner struct {
	Store    *db.Store
	Interval time.Duration

	mu       sync.Mutex // serializes scans
	stateMu  sync.Mutex
	running  bool
	lastScan time.Time
	lastErr  string
	trigger  chan struct{}
}

func New(store *db.Store, interval time.Duration) *Scanner {
	return &Scanner{Store: store, Interval: interval, trigger: make(chan struct{}, 1)}
}

// Trigger asks for a scan soon without blocking. Requests made while a scan is
// pending are coalesced, and scans never overlap because they hold s.mu.
func (s *Scanner) Trigger() {
	select {
	case s.trigger <- struct{}{}:
	default:
	}
}

// Run scans shortly after startup, whenever Trigger is called (e.g. after the
// WebDAV config is saved) and then once per Interval.
func (s *Scanner) Run(ctx context.Context, startupDelay time.Duration) {
	timer := time.NewTimer(startupDelay)
	defer timer.Stop()
	var tick <-chan time.Time
	var ticker *time.Ticker
	if s.Interval > 0 {
		ticker = time.NewTicker(s.Interval)
		defer ticker.Stop()
		tick = ticker.C
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			s.ScanOnce(ctx)
		case <-s.trigger:
			s.ScanOnce(ctx)
		case <-tick:
			s.ScanOnce(ctx)
		}
	}
}

func titleFromPath(p string) string {
	base := path.Base(p)
	ext := path.Ext(base)
	t := strings.TrimSpace(strings.TrimSuffix(base, ext))
	if t == "" {
		return base
	}
	return t
}

// ScanOnce performs one scan. It returns the changes applied. On any listing
// error the index is left untouched.
func (s *Scanner) ScanOnce(ctx context.Context) (db.ScanResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var res db.ScanResult
	cfg, err := s.Store.GetWebDAVConfig()
	if err != nil {
		return res, err
	}
	if cfg == nil || strings.TrimSpace(cfg.URL) == "" {
		return res, nil
	}
	start := time.Now()
	client := webdav.NewClient(cfg.URL, cfg.Username, cfg.Password, cfg.BaseDir)
	files, err := client.ListFiles(ctx)
	if err != nil {
		s.setState(err)
		log.Printf("[WARN] WebDAV scan failed, index left unchanged: %v", err)
		return res, err
	}
	// If the configuration changed while listing, discard this listing.
	after, err := s.Store.GetWebDAVConfig()
	if err != nil {
		return res, err
	}
	if after == nil || after.URL != cfg.URL || after.BaseDir != cfg.BaseDir || after.Username != cfg.Username || after.UpdatedAt != cfg.UpdatedAt {
		log.Printf("[INFO] WebDAV config changed during scan, discarding listing")
		return res, nil
	}
	var scanned []db.ScannedFile
	for _, f := range files {
		ext := strings.ToLower(strings.TrimPrefix(path.Ext(f.Path), "."))
		if !supported[ext] {
			continue
		}
		scanned = append(scanned, db.ScannedFile{Path: f.Path, Format: ext, Title: titleFromPath(f.Path), Size: f.Size, ModTime: f.ModTime, ETag: f.ETag})
	}
	res, err = s.Store.ApplyScan(scanned, start)
	if err != nil {
		s.setState(err)
		log.Printf("[WARN] WebDAV scan index update failed: %v", err)
		return res, err
	}
	s.setState(nil)
	if res.Changed {
		log.Printf("[INFO] WebDAV scan updated index: +%d ~%d -%d", res.Added, res.Updated, res.Removed)
	}
	return res, nil
}

func (s *Scanner) setState(err error) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	s.lastScan = time.Now()
	if err != nil {
		s.lastErr = err.Error()
	} else {
		s.lastErr = ""
	}
}
