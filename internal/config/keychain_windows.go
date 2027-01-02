//go:build windows

package config

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const cryptProtectUIForbidden = 0x1

var emptyDPAPIByte byte

type dataBlob struct {
	cbData uint32
	pbData *byte
}

var (
	crypt32                = syscall.NewLazyDLL("crypt32.dll")
	procCryptProtectData   = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData = crypt32.NewProc("CryptUnprotectData")
	kernel32DPAPI          = syscall.NewLazyDLL("kernel32.dll")
	procLocalFree          = kernel32DPAPI.NewProc("LocalFree")
)

func bytesToBlob(b []byte) dataBlob {
	if len(b) == 0 {
		return dataBlob{pbData: &emptyDPAPIByte}
	}
	return dataBlob{
		cbData: uint32(len(b)),
		pbData: &b[0],
	}
}

func blobToBytes(b dataBlob) []byte {
	if b.cbData == 0 || b.pbData == nil {
		return nil
	}
	src := unsafe.Slice(b.pbData, b.cbData)
	out := make([]byte, len(src))
	copy(out, src)
	return out
}

func dpapiProtect(plain []byte) ([]byte, error) {
	in := bytesToBlob(plain)
	var out dataBlob
	r, _, err := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(&in)),
		0,
		0,
		0,
		0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(plain)
	runtime.KeepAlive(&in)
	if r == 0 {
		return nil, err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	return blobToBytes(out), nil
}

func dpapiUnprotect(cipher []byte) ([]byte, error) {
	in := bytesToBlob(cipher)
	var out dataBlob
	r, _, err := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(&in)),
		0,
		0,
		0,
		0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(cipher)
	runtime.KeepAlive(&in)
	if r == 0 {
		return nil, err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	return blobToBytes(out), nil
}

// windowsDPAPIStore encrypts each secret with native Win32 CurrentUser DPAPI
// (crypt32.dll CryptProtectData/CryptUnprotectData) without CGO or spawning PowerShell.
type windowsDPAPIStore struct{}

func (windowsDPAPIStore) Available() bool {
	return procCryptProtectData.Find() == nil && procCryptUnprotectData.Find() == nil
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
	encrypted, err := dpapiProtect([]byte(secret))
	if err != nil {
		return err
	}
	encoded := []byte(base64.StdEncoding.EncodeToString(encrypted))
	if err := os.WriteFile(p, encoded, 0o600); err != nil {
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
	cipher, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		return "", err
	}
	plain, err := dpapiUnprotect(cipher)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (w windowsDPAPIStore) Delete(account string) error {
	if !isSafeKeychainAccount(account) {
		return nil
	}
	_ = os.Remove(w.blobPath(account))
	return nil
}
