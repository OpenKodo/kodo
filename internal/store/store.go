package store

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/OpenKodo/kodo/internal/config"
)

// SessionStore persists Kodo threads atomically to ~/.kodo/sessions.json (zero CGO).
type SessionStore struct {
	Path string
}

func Default() *SessionStore {
	return &SessionStore{Path: filepath.Join(config.DataDir(), "sessions.json")}
}

func (s *SessionStore) Save(v any) error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.Path)
}

func (s *SessionStore) Load(dst any) error {
	data, err := os.ReadFile(s.Path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}
