package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"git.linuxacme.com/liyepan/VoiletBook/server/internal/api"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/config"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/db"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/pdfpages"
	"git.linuxacme.com/liyepan/VoiletBook/server/internal/scanner"
)

//go:embed all:webdist
var embeddedWeb embed.FS

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	store, err := db.Open(cfg.DBDir, cfg.JWTSecret)
	if err != nil {
		log.Fatalf("failed to open sqlite db: %v", err)
	}
	defer store.Close()

	if err := store.EnsureAdmin(cfg.AdminUsername, cfg.AdminPassword, cfg.AdminEmail); err != nil {
		log.Fatalf("failed to seed admin user: %v", err)
	}
	log.Printf("VoiletBook v%s initialized (db=%s, admin=%s <%s>)", api.AppVersion, cfg.DBDir, cfg.AdminUsername, cfg.AdminEmail)

	webFS, err := fs.Sub(embeddedWeb, "webdist")
	if err != nil {
		log.Fatalf("failed to mount embedded webdist: %v", err)
	}

	srv := api.NewServer(cfg, store, webFS)
	srv.PDF = pdfpages.New(filepath.Join(cfg.DBDir, "cache", "pdf"), cfg.PDFCacheMaxBytes, 2)

	// Server-side WebDAV scanning keeps the SQLite book index up to date.
	scan := scanner.New(store, cfg.ScanInterval)
	srv.OnWebDAVSaved = scan.Trigger
	scanCtx, stopScan := context.WithCancel(context.Background())
	defer stopScan()
	go scan.Run(scanCtx, 3*time.Second)
	if cfg.ScanInterval > 0 {
		log.Printf("WebDAV scanner enabled (interval %s)", cfg.ScanInterval)
	} else {
		log.Printf("WebDAV periodic scanner disabled (WEBDAV_SCAN_INTERVAL=0); scanning on startup and config save only")
	}
	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 30 * time.Second,
	}

	go func() {
		log.Printf("VoiletBook listening on http://0.0.0.0:%s", cfg.Port)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Println("Shutting down VoiletBook...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}
