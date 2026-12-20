package mcpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	mediaRoutePrefix   = "/public/temp/"
	mediaMaxAge        = 10 * time.Minute
	mediaJanitorEvery  = 1 * time.Minute
	defaultBackendBase = "https://na-api-nue-api-e7bfd3f4.koyeb.app"
)

var (
	mediaOnce sync.Once
	mediaMu   sync.RWMutex
	mediaDir  string
	mediaBase string
)

func mediaStoreConfig() (dir string, base string) {
	dir = strings.TrimSpace(os.Getenv("MCP_MEDIA_DIR"))
	if dir == "" {
		// Use an OS-writable temp location by default (Koyeb/container FS may not
		// allow creating dirs in the working directory). The public URL path stays /public/temp/.
		dir = filepath.Join(os.TempDir(), "puru-mcp-media")
	}
	dir = filepath.Clean(dir)

	base = strings.TrimSpace(os.Getenv("PUBLIC_MEDIA_BASE_URL"))
	if base == "" {
		base = strings.TrimSpace(os.Getenv("BACKEND_URL"))
	}
	if base == "" {
		base = strings.TrimSpace(os.Getenv("NEXT_PUBLIC_BACKEND_URL"))
	}
	if base == "" {
		base = defaultBackendBase
	}
	base = strings.TrimRight(base, "/")

	mediaMu.Lock()
	if mediaDir == "" {
		mediaDir = dir
	}
	if mediaBase == "" {
		mediaBase = base
	}
	mediaMu.Unlock()
	return currentMediaDir(), currentMediaBase()
}

func currentMediaDir() string {
	mediaMu.RLock()
	d := mediaDir
	mediaMu.RUnlock()
	if d != "" {
		return d
	}
	d = strings.TrimSpace(os.Getenv("MCP_MEDIA_DIR"))
	if d == "" {
		d = filepath.Join(".", "public", "temp")
	}
	return filepath.Clean(d)
}

func currentMediaBase() string {
	mediaMu.RLock()
	b := mediaBase
	mediaMu.RUnlock()
	if b != "" {
		return b
	}
	b = strings.TrimSpace(os.Getenv("PUBLIC_MEDIA_BASE_URL"))
	if b == "" {
		b = strings.TrimSpace(os.Getenv("BACKEND_URL"))
	}
	if b == "" {
		b = strings.TrimSpace(os.Getenv("NEXT_PUBLIC_BACKEND_URL"))
	}
	if b == "" {
		b = defaultBackendBase
	}
	return strings.TrimRight(b, "/")
}

func setMediaStore(dir, base string) {
	mediaMu.Lock()
	mediaDir = filepath.Clean(dir)
	mediaBase = strings.TrimRight(base, "/")
	mediaMu.Unlock()
}

func ensureMediaStore() (string, error) {
	dir := currentMediaDir()
	if dir == "" {
		dir, _ = mediaStoreConfig()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		// Fallback to OS temp dir if configured dir is not writable.
		fallback := filepath.Join(os.TempDir(), "puru-mcp-media")
		if err2 := os.MkdirAll(fallback, 0o755); err2 != nil {
			return "", fmt.Errorf("create media dir: %w", err)
		}
		dir = fallback
	}
	mediaMu.Lock()
	mediaDir = dir
	mediaMu.Unlock()
	mediaOnce.Do(func() {
		startMediaJanitor(dir, mediaMaxAge, mediaJanitorEvery)
	})
	return dir, nil
}

// savePublicMedia stores bytes as a self-hosted file under /public/temp/ and
// returns its public URL. Files are auto-deleted by the janitor after 10 minutes.
func savePublicMedia(_ context.Context, filename string, data []byte) (string, error) {
	dir, err := ensureMediaStore()
	if err != nil {
		return "", err
	}

	name := safeMediaFilename(filename)
	full := filepath.Join(dir, name)

	// Write atomically-ish: temp then rename, so partial files are not served.
	tmp := full + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		// Retry once after ensuring dir exists (can be wiped).
		if mkErr := os.MkdirAll(dir, 0o755); mkErr == nil {
			err = os.WriteFile(tmp, data, 0o644)
		}
		if err != nil {
			return "", fmt.Errorf("write media file: %w", err)
		}
	}
	if err := os.Rename(tmp, full); err != nil {
		_ = os.Remove(tmp)
		// Fallback: direct write.
		if err2 := os.WriteFile(full, data, 0o644); err2 != nil {
			return "", fmt.Errorf("store media file: %w", err2)
		}
	}

	return currentMediaBase() + mediaRoutePrefix + name, nil
}

func safeMediaFilename(filename string) string {
	base := filepath.Base(strings.TrimSpace(filename))
	ext := strings.ToLower(filepath.Ext(base))
	// allow only simple extensions
	ext = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' {
			return r
		}
		return -1
	}, ext)
	if ext == "" || ext == "." {
		ext = ".bin"
	}
	if len(ext) > 16 {
		ext = ext[:16]
	}
	return fmt.Sprintf("%d-%s%s", time.Now().UnixMilli(), randomHex(8), ext)
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		// fallback to timestamp entropy only
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func startMediaJanitor(dir string, maxAge, interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		// Run once at startup too.
		cleanupMediaDir(dir, maxAge)
		for range ticker.C {
			// Use current dir so config/env overrides are respected.
			cleanupMediaDir(currentMediaDir(), maxAge)
		}
	}()
}

func cleanupMediaDir(dir string, maxAge time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	now := time.Now()
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		full := filepath.Join(dir, name)
		info, err := e.Info()
		if err != nil {
			// stubborn metadata: try removing anyway if it looks old by name or just retry delete
			_ = forceRemoveFile(full)
			continue
		}
		age := now.Sub(info.ModTime())
		if age < maxAge {
			continue
		}
		_ = forceRemoveFile(full)
	}
}

func forceRemoveFile(path string) error {
	err := os.Remove(path)
	if err == nil || os.IsNotExist(err) {
		return nil
	}
	// Stubborn file: make writable then retry (handles read-only attrs; on
	// Windows may also help with some permission cases).
	_ = os.Chmod(path, 0o666)
	err = os.Remove(path)
	if err == nil || os.IsNotExist(err) {
		return nil
	}
	// Last resort: rename out of the way so it stops being served, then retry delete.
	trash := path + ".delete-" + randomHex(4)
	if renErr := os.Rename(path, trash); renErr == nil {
		if err2 := os.Remove(trash); err2 == nil || os.IsNotExist(err2) {
			return nil
		}
		// leave .delete-* for next janitor pass
		return err
	}
	return err
}
