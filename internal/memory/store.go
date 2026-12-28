package memory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/OpenKodo/kodo/internal/config"
)

type Entry struct {
	ID        string    `json:"id"`
	Scope     string    `json:"scope"` // "global" or workspace basename
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
}

// Store persists user-editable cross-session memories locally in ~/.kodo/memory.json
// and mirrors them to human-readable ~/.kodo/MEMORY.md.
type Store struct {
	mu      sync.RWMutex
	Path    string
	MDPath  string
	entries []Entry
}

func Default() *Store {
	base := config.DataDir()
	s := &Store{
		Path:   filepath.Join(base, "memory.json"),
		MDPath: filepath.Join(base, "MEMORY.md"),
	}
	s.load()
	return s
}

func NewAt(dir string) *Store {
	s := &Store{
		Path:   filepath.Join(dir, "memory.json"),
		MDPath: filepath.Join(dir, "MEMORY.md"),
	}
	s.load()
	return s
}

func (s *Store) load() {
	data, err := os.ReadFile(s.Path)
	if err != nil {
		return
	}
	var list []Entry
	if err := json.Unmarshal(data, &list); err == nil {
		s.entries = list
	}
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.entries, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.Path); err != nil {
		return err
	}

	// Mirror to human-readable MEMORY.md
	var md strings.Builder
	md.WriteString("# Kodo Local Memory\n\n")
	for _, e := range s.entries {
		fmt.Fprintf(&md, "- **[%s]** %s\n", e.Scope, e.Content)
	}
	_ = os.WriteFile(s.MDPath, []byte(md.String()), 0o600)
	return nil
}

func (s *Store) List() []Entry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Entry(nil), s.entries...)
}

func (s *Store) Add(scope, content string) Entry {
	content = strings.TrimSpace(content)
	if content == "" {
		return Entry{}
	}
	if strings.TrimSpace(scope) == "" {
		scope = "global"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// Avoid exact duplicates
	for _, existing := range s.entries {
		if strings.EqualFold(existing.Content, content) {
			return existing
		}
	}
	e := Entry{
		ID:        fmt.Sprintf("mem-%d", time.Now().UnixNano()%1000000),
		Scope:     scope,
		Content:   content,
		CreatedAt: time.Now(),
	}
	s.entries = append([]Entry{e}, s.entries...)
	if len(s.entries) > 200 {
		s.entries = s.entries[:200]
	}
	_ = s.saveLocked()
	return e
}

func (s *Store) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, e := range s.entries {
		if e.ID == id {
			s.entries = append(s.entries[:i], s.entries[i+1:]...)
			_ = s.saveLocked()
			return true
		}
	}
	return false
}

func (s *Store) Search(query string) []Entry {
	q := strings.ToLower(strings.TrimSpace(query))
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []Entry
	for _, e := range s.entries {
		if q == "" || strings.Contains(strings.ToLower(e.Content), q) || strings.Contains(strings.ToLower(e.Scope), q) {
			out = append(out, e)
		}
	}
	return out
}

// RelevantBrief returns a compact memory snippet for Turn 1 of a new session (preserving KV prefix).
func (s *Store) RelevantBrief(workspace string, maxItems int) string {
	if maxItems <= 0 {
		maxItems = 8
	}
	wsName := filepath.Base(workspace)
	s.mu.RLock()
	defer s.mu.RUnlock()
	var picked []string
	for _, e := range s.entries {
		if e.Scope == "global" || strings.EqualFold(e.Scope, wsName) {
			picked = append(picked, fmt.Sprintf("- [%s] %s", e.Scope, e.Content))
			if len(picked) >= maxItems {
				break
			}
		}
	}
	if len(picked) == 0 {
		return ""
	}
	return "[Kodo Local Memory]\n" + strings.Join(picked, "\n")
}
