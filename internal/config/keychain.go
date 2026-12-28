package config

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	KeychainRefPrefix = "$keychain:"
	keychainService   = "ai.openkodo.kodo"
)

// SecretStore abstracts OS-native encrypted credential storage (macOS Keychain, Linux Secret Service,
// Windows CurrentUser DPAPI) without CGO, while supporting deterministic in-memory injection in tests.
type SecretStore interface {
	Available() bool
	Put(account, secret string) error
	Get(account string) (string, error)
	Delete(account string) error
}

var (
	secretStoreMu       sync.RWMutex
	secretStoreOverride SecretStore
)

// SetSecretStoreForTesting overrides the active SecretStore (pass nil to restore default behavior).
func SetSecretStoreForTesting(s SecretStore) {
	secretStoreMu.Lock()
	secretStoreOverride = s
	secretStoreMu.Unlock()
}

func activeSecretStore() SecretStore {
	secretStoreMu.RLock()
	ov := secretStoreOverride
	secretStoreMu.RUnlock()
	if ov != nil {
		return ov
	}
	if os.Getenv("KODO_DISABLE_KEYCHAIN") != "" || isTestBinary() {
		return noopSecretStore{}
	}
	switch runtime.GOOS {
	case "darwin":
		return darwinKeychainStore{}
	case "linux":
		return linuxSecretToolStore{}
	case "windows":
		return windowsDPAPIStore{}
	default:
		return noopSecretStore{}
	}
}

func isTestBinary() bool {
	arg0 := os.Args[0]
	return strings.HasSuffix(arg0, ".test") || strings.HasSuffix(arg0, ".test.exe") || strings.Contains(arg0, "/_test/")
}

type noopSecretStore struct{}

func (noopSecretStore) Available() bool                  { return false }
func (noopSecretStore) Put(string, string) error         { return errors.New("keychain disabled") }
func (noopSecretStore) Get(string) (string, error)       { return "", errors.New("keychain disabled") }
func (noopSecretStore) Delete(string) error              { return nil }

// MemorySecretStore is an in-memory SecretStore implementation for deterministic unit tests.
type MemorySecretStore struct {
	mu    sync.Mutex
	items map[string]string
}

func NewMemorySecretStore() *MemorySecretStore {
	return &MemorySecretStore{items: map[string]string{}}
}

func (m *MemorySecretStore) Available() bool { return true }

func (m *MemorySecretStore) Put(account, secret string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[account] = secret
	return nil
}

func (m *MemorySecretStore) Get(account string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.items[account]
	if !ok {
		return "", errors.New("secret not found")
	}
	return v, nil
}

func (m *MemorySecretStore) Delete(account string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.items, account)
	return nil
}

func isSafeKeychainAccount(account string) bool {
	if account == "" {
		return false
	}
	for _, r := range account {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') && r != ':' && r != '-' && r != '_' && r != '.' {
			return false
		}
	}
	return true
}

// darwinKeychainStore uses `/usr/bin/security -i` over stdin with hex-encoded `-X` payloads so secrets
// never appear in process argv (`ps aux`) and require zero CGO.
type darwinKeychainStore struct{}

func (darwinKeychainStore) Available() bool {
	_, err := os.Stat("/usr/bin/security")
	return err == nil
}

func (d darwinKeychainStore) Put(account, secret string) error {
	if !isSafeKeychainAccount(account) {
		return errors.New("invalid keychain account name")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	hexSecret := hex.EncodeToString([]byte(secret))
	stdinLine := fmt.Sprintf("add-generic-password -U -s %q -a %q -X %q\n", keychainService, account, hexSecret)
	cmd := exec.CommandContext(ctx, "/usr/bin/security", "-i")
	cmd.Stdin = strings.NewReader(stdinLine)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("security add-generic-password: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	got, err := d.Get(account)
	if err != nil || got != secret {
		return errors.New("keychain readback verification failed")
	}
	return nil
}

func (darwinKeychainStore) Get(account string) (string, error) {
	if !isSafeKeychainAccount(account) {
		return "", errors.New("invalid keychain account name")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/security", "find-generic-password", "-s", keychainService, "-a", account, "-w")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return strings.TrimSuffix(strings.TrimSuffix(stdout.String(), "\n"), "\r"), nil
}

func (darwinKeychainStore) Delete(account string) error {
	if !isSafeKeychainAccount(account) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, "/usr/bin/security", "delete-generic-password", "-s", keychainService, "-a", account).Run()
	return nil
}

// linuxSecretToolStore uses freedesktop Secret Service (`secret-tool`) via stdin when available.
type linuxSecretToolStore struct{}

func (linuxSecretToolStore) Available() bool {
	if strings.TrimSpace(os.Getenv("DBUS_SESSION_BUS_ADDRESS")) == "" {
		return false
	}
	_, err := exec.LookPath("secret-tool")
	return err == nil
}

func (l linuxSecretToolStore) Put(account, secret string) error {
	if !isSafeKeychainAccount(account) {
		return errors.New("invalid keychain account name")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "secret-tool", "store", "--label=Kodo API Credential", "service", keychainService, "account", account)
	cmd.Stdin = strings.NewReader(secret)
	if err := cmd.Run(); err != nil {
		return err
	}
	got, err := l.Get(account)
	if err != nil || got != secret {
		return errors.New("secret-tool readback verification failed")
	}
	return nil
}

func (linuxSecretToolStore) Get(account string) (string, error) {
	if !isSafeKeychainAccount(account) {
		return "", errors.New("invalid keychain account name")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "secret-tool", "lookup", "service", keychainService, "account", account).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(strings.TrimSuffix(string(out), "\n"), "\r"), nil
}

func (linuxSecretToolStore) Delete(account string) error {
	if !isSafeKeychainAccount(account) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, "secret-tool", "clear", "service", keychainService, "account", account).Run()
	return nil
}

// windowsDPAPIStore encrypts each secret with Windows CurrentUser DPAPI via stdin so secrets are bound
// to the logged-in Windows user account without CGO or command-line exposure.
type windowsDPAPIStore struct{}

func (windowsDPAPIStore) Available() bool {
	_, err := exec.LookPath("powershell")
	return err == nil
}

func (windowsDPAPIStore) blobPath(account string) string {
	safe := strings.ReplaceAll(account, ":", "_")
	return filepath.Join(DataDir(), "keystore", safe+".dpapi")
}

func (w windowsDPAPIStore) Put(account, secret string) error {
	if !isSafeKeychainAccount(account) {
		return errors.New("invalid keychain account name")
	}
	p := w.blobPath(account)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	script := `Add-Type -AssemblyName System.Security; $s = [Console]::In.ReadToEnd(); $b = [Text.Encoding]::UTF8.GetBytes($s); $e = [Security.Cryptography.ProtectedData]::Protect($b, $null, [Security.Cryptography.DataProtectionScope]::CurrentUser); [Convert]::ToBase64String($e)`
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Stdin = strings.NewReader(secret)
	out, err := cmd.Output()
	if err != nil {
		return err
	}
	if err := os.WriteFile(p, bytes.TrimSpace(out), 0o600); err != nil {
		return err
	}
	got, err := w.Get(account)
	if err != nil || got != secret {
		return errors.New("dpapi readback verification failed")
	}
	return nil
}

func (w windowsDPAPIStore) Get(account string) (string, error) {
	if !isSafeKeychainAccount(account) {
		return "", errors.New("invalid keychain account name")
	}
	raw, err := os.ReadFile(w.blobPath(account))
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	script := `Add-Type -AssemblyName System.Security; $b64 = [Console]::In.ReadToEnd().Trim(); $e = [Convert]::FromBase64String($b64); $d = [Security.Cryptography.ProtectedData]::Unprotect($e, $null, [Security.Cryptography.DataProtectionScope]::CurrentUser); [Console]::Out.Write([Text.Encoding]::UTF8.GetString($d))`
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Stdin = bytes.NewReader(raw)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func (w windowsDPAPIStore) Delete(account string) error {
	if !isSafeKeychainAccount(account) {
		return nil
	}
	_ = os.Remove(w.blobPath(account))
	return nil
}
