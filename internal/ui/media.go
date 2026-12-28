package kodoui

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

type mediaKind int

const (
	mediaLoading mediaKind = iota
	mediaBitmap
	mediaSVG
	mediaVideo
	mediaError
)

type mediaEntry struct {
	kind   mediaKind
	bitmap *ui.Bitmap
	svg    *ui.SVG
	player *ui.VideoPlayer
	errMsg string
}

// MediaCache asynchronously loads and caches GPU bitmaps, SVGs, GIFs, and hardware-decoded videos.
type MediaCache struct {
	mu           sync.RWMutex
	entries      map[string]*mediaEntry
	onInvalidate func()
}

func NewMediaCache(onInvalidate func()) *MediaCache {
	return &MediaCache{
		entries:      map[string]*mediaEntry{},
		onInvalidate: onInvalidate,
	}
}

func isVideoPath(src string) bool {
	clean := strings.ToLower(strings.SplitN(src, "?", 2)[0])
	for _, ext := range []string{".mp4", ".mov", ".webm", ".m4v", ".m3u8"} {
		if strings.HasSuffix(clean, ext) {
			return true
		}
	}
	return false
}

func isGIFPath(src string) bool {
	clean := strings.ToLower(strings.SplitN(src, "?", 2)[0])
	return strings.HasSuffix(clean, ".gif")
}

func isImagePath(src string) bool {
	clean := strings.ToLower(strings.SplitN(src, "?", 2)[0])
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".webp", ".bmp", ".svg", ".gif"} {
		if strings.HasSuffix(clean, ext) {
			return true
		}
	}
	return false
}

func resolveMediaSource(workspace, raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "file://") {
		s = strings.TrimPrefix(s, "file://")
	}
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") || filepath.IsAbs(s) {
		return s
	}
	if workspace != "" {
		return filepath.Join(workspace, s)
	}
	return s
}

func (m *MediaCache) Get(workspace, raw string) *mediaEntry {
	resolved := resolveMediaSource(workspace, raw)
	m.mu.RLock()
	if e, ok := m.entries[resolved]; ok {
		m.mu.RUnlock()
		return e
	}
	m.mu.RUnlock()

	// Hardware video players must be opened on the main thread (AVFoundation/MediaFoundation)
	if isVideoPath(resolved) {
		var p *ui.VideoPlayer
		var err error
		if strings.HasPrefix(resolved, "http://") || strings.HasPrefix(resolved, "https://") {
			p, err = video.OpenURL(resolved)
		} else {
			p, err = video.Open(resolved)
		}
		e := &mediaEntry{}
		if err != nil {
			e.kind = mediaError
			e.errMsg = err.Error()
		} else {
			p.SetLoop(true)
			e.kind = mediaVideo
			e.player = p
		}
		m.mu.Lock()
		m.entries[resolved] = e
		m.mu.Unlock()
		return e
	}

	// Local images can decode immediately if small; remote URLs fetch asynchronously
	if !strings.HasPrefix(resolved, "http://") && !strings.HasPrefix(resolved, "https://") {
		e := decodeMediaBytes(resolved, nil)
		m.mu.Lock()
		m.entries[resolved] = e
		m.mu.Unlock()
		return e
	}

	loading := &mediaEntry{kind: mediaLoading}
	m.mu.Lock()
	m.entries[resolved] = loading
	m.mu.Unlock()

	go func() {
		client := &http.Client{Timeout: 12 * time.Second}
		resp, err := client.Get(resolved)
		var entry *mediaEntry
		if err != nil {
			entry = &mediaEntry{kind: mediaError, errMsg: err.Error()}
		} else {
			defer resp.Body.Close()
			data, rerr := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
			if rerr != nil {
				entry = &mediaEntry{kind: mediaError, errMsg: rerr.Error()}
			} else {
				entry = decodeMediaBytes(resolved, data)
			}
		}
		m.mu.Lock()
		m.entries[resolved] = entry
		m.mu.Unlock()
		if m.onInvalidate != nil {
			m.onInvalidate()
		}
	}()

	return loading
}

func decodeMediaBytes(resolved string, data []byte) *mediaEntry {
	if data == nil {
		var err error
		data, err = os.ReadFile(resolved)
		if err != nil {
			return &mediaEntry{kind: mediaError, errMsg: err.Error()}
		}
	}
	lower := strings.ToLower(strings.SplitN(resolved, "?", 2)[0])
	if strings.HasSuffix(lower, ".svg") || bytes.HasPrefix(bytes.TrimSpace(data), []byte("<svg")) {
		svg, err := ui.ParseSVG(data)
		if err != nil {
			return &mediaEntry{kind: mediaError, errMsg: err.Error()}
		}
		return &mediaEntry{kind: mediaSVG, svg: svg}
	}
	if isGIFPath(lower) {
		dec, err := ui.NewGIFDecoder(data)
		if err == nil {
			if p, perr := ui.NewVideoPlayer(dec); perr == nil {
				p.SetLoop(true)
				return &mediaEntry{kind: mediaVideo, player: p}
			}
		}
	}
	bmp, err := ui.DecodeBitmapScaled(data, 1200)
	if err != nil {
		return &mediaEntry{kind: mediaError, errMsg: err.Error()}
	}
	return &mediaEntry{kind: mediaBitmap, bitmap: bmp}
}

func (m *MediaCache) Invalidate(workspace, raw string) {
	if m == nil {
		return
	}
	resolved := resolveMediaSource(workspace, raw)
	m.mu.Lock()
	if e, ok := m.entries[resolved]; ok {
		if e.player != nil {
			e.player.Close()
		}
		delete(m.entries, resolved)
	}
	m.mu.Unlock()
}

func (m *MediaCache) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.entries {
		if e.player != nil {
			e.player.Close()
		}
	}
	m.entries = map[string]*mediaEntry{}
}
