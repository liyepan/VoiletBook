package config

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port             string
	DBDir            string
	AdminUsername    string
	AdminPassword    string
	AdminEmail       string
	JWTSecret        string
	ScanInterval     time.Duration
	PDFCacheMaxBytes int64
}

func Load() (*Config, error) {
	port := getEnv("PORT", "8080")
	dbDir := getEnv("DB_DIR", "/app/db")
	adminUser := getEnv("ADMIN_USERNAME", "admin")
	adminPass := os.Getenv("ADMIN_PASSWORD")
	if strings.TrimSpace(adminPass) == "" {
		adminPass = "admin123"
		log.Println("[WARN] ADMIN_PASSWORD is not set; using default password 'admin123'. Please set ADMIN_PASSWORD in Docker env!")
	}
	adminEmail := getEnv("ADMIN_EMAIL", "admin@voiletbook.local")

	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dbDir, "avatars"), 0o755); err != nil {
		return nil, err
	}

	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if jwtSecret == "" {
		secretPath := filepath.Join(dbDir, ".jwt_secret")
		data, err := os.ReadFile(secretPath)
		if err == nil && len(strings.TrimSpace(string(data))) >= 32 {
			jwtSecret = strings.TrimSpace(string(data))
		} else {
			buf := make([]byte, 32)
			if _, err := rand.Read(buf); err != nil {
				return nil, err
			}
			jwtSecret = hex.EncodeToString(buf)
			if err := os.WriteFile(secretPath, []byte(jwtSecret), 0o600); err != nil {
				return nil, err
			}
		}
	}

	scanInterval := 5 * time.Minute
	if v := strings.TrimSpace(os.Getenv("WEBDAV_SCAN_INTERVAL")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d >= 0 {
			scanInterval = d
		} else {
			log.Printf("[WARN] invalid WEBDAV_SCAN_INTERVAL %q; using default %s", v, scanInterval)
		}
	}

	pdfCache := int64(4) << 30
	if v := strings.TrimSpace(os.Getenv("PDF_CACHE_MAX_MB")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			pdfCache = n << 20
		}
	}

	return &Config{
		PDFCacheMaxBytes: pdfCache,
		ScanInterval:     scanInterval,
		Port:             port,
		DBDir:            dbDir,
		AdminUsername:    strings.TrimSpace(adminUser),
		AdminPassword:    adminPass,
		AdminEmail:       strings.TrimSpace(adminEmail),
		JWTSecret:        jwtSecret,
	}, nil
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
