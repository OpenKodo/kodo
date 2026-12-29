package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type archiveEntry struct {
	name     string
	content  string
	mode     os.FileMode
	typeflag byte
	linkname string
}

func makeTarGz(t *testing.T, entries []archiveEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		if e.name == "" {
			continue
		}
		tf := e.typeflag
		if tf == 0 {
			if strings.HasSuffix(e.name, "/") {
				tf = tar.TypeDir
			} else {
				tf = tar.TypeReg
			}
		}
		mode := e.mode
		if mode == 0 {
			if tf == tar.TypeDir {
				mode = 0o755
			} else {
				mode = 0o644
			}
		}
		hdr := &tar.Header{
			Name:     e.name,
			Mode:     int64(mode),
			Typeflag: tf,
			Linkname: e.linkname,
		}
		if tf == tar.TypeReg || tf == tar.TypeRegA {
			hdr.Size = int64(len(e.content))
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("write tar header: %v", err)
		}
		if tf == tar.TypeReg || tf == tar.TypeRegA {
			if _, err := io.WriteString(tw, e.content); err != nil {
				t.Fatalf("write tar body: %v", err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	return buf.Bytes()
}

func makeZip(t *testing.T, entries []archiveEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		if e.name == "" {
			continue
		}
		hdr := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		mode := e.mode
		if mode == 0 {
			mode = 0o644
		}
		hdr.SetMode(mode)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("write zip entry: %v", err)
		}
		if e.typeflag == tar.TypeDir || strings.HasSuffix(e.name, "/") {
			continue
		}
		body := e.content
		if mode&os.ModeSymlink != 0 {
			body = e.linkname
		}
		if _, err := io.WriteString(w, body); err != nil {
			t.Fatalf("write zip body: %v", err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func shaHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func allPlatformAssets(archive []byte) map[string][]byte {
	return map[string][]byte{
		"kodo-0.6.0-linux-amd64.tar.gz": archive,
		"kodo-0.6.0-linux-arm64.tar.gz": archive,
		"kodo-0.6.0-windows-amd64.zip":  archive,
		"kodo-0.6.0-windows-arm64.zip":  archive,
		"Kodo-0.6.0-macos-arm64.zip":    archive,
		"Kodo-0.6.0-macos-amd64.zip":    archive,
	}
}

// releaseServer serves a latest release plus its assets and checksum file.
func releaseServer(t *testing.T, tag string, assets map[string][]byte) (*httptest.Server, *Release) {
	t.Helper()
	var sums strings.Builder
	names := make([]string, 0, len(assets))
	for name, data := range assets {
		names = append(names, name)
		sums.WriteString(shaHex(data) + "  " + name + "\n")
	}
	assets[ChecksumAssetName] = []byte(sums.String())
	names = append(names, ChecksumAssetName)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/"+Repo+"/releases/latest":
			rel := Release{TagName: tag, HTMLURL: "https://github.com/" + Repo + "/releases/tag/" + tag}
			for _, name := range names {
				rel.Assets = append(rel.Assets, Asset{
					Name:        name,
					DownloadURL: srv.URL + "/assets/" + name,
					Size:        int64(len(assets[name])),
				})
			}
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(rel); err != nil {
				t.Errorf("encode release: %v", err)
			}
		case strings.HasPrefix(r.URL.Path, "/assets/"):
			name := strings.TrimPrefix(r.URL.Path, "/assets/")
			data, ok := assets[name]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	resp, err := srv.Client().Get(srv.URL + "/repos/" + Repo + "/releases/latest")
	if err != nil {
		t.Fatalf("fetch test release: %v", err)
	}
	defer resp.Body.Close()
	var rel Release
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		t.Fatalf("decode test release: %v", err)
	}
	return srv, &rel
}

func TestIsDevVersionAndDisplayVersion(t *testing.T) {
	devCases := []struct {
		v    string
		want bool
	}{
		{"", true},
		{"dev", true},
		{"devel", true},
		{"0.5.1", false},
		{"v0.5.1", false},
		{"V1.0.0", false},
		{"v0.6.0-beta.1", false},
		{"0.6.0+build.5", false},
		{"0..1", true},
		{"abc.1", true},
	}
	for _, tc := range devCases {
		if got := IsDevVersion(tc.v); got != tc.want {
			t.Errorf("IsDevVersion(%q) = %v, want %v", tc.v, got, tc.want)
		}
	}

	dispCases := []struct {
		v, want string
	}{
		{"", "dev"},
		{"dev", "dev"},
		{"0.5.1", "v0.5.1"},
		{"v0.5.2", "v0.5.2"},
		{"V1.0.0", "v1.0.0"},
		{"  0.5.3  ", "v0.5.3"},
	}
	for _, tc := range dispCases {
		if got := DisplayVersion(tc.v); got != tc.want {
			t.Errorf("DisplayVersion(%q) = %q, want %q", tc.v, got, tc.want)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.5.0", "0.5.0", 0},
		{"V1.0.0", "1.0.0", 0},
		{"v0.5.2", "0.5.1", 1},
		{"0.6.0", "0.5.0", 1},
		{"0.5.1", "0.5.0", 1},
		{"0.10.0", "0.9.9", 1},
		{"1.0", "1.0.0", 0},
		{"v0.6.0-beta.1", "0.5.0", 1},
		{"0.6.0", "0.6.0-beta.1", 1},
		{"0.6.0-beta.1", "0.6.0-beta.2", -1},
		{"0.6.0-beta.10", "0.6.0-beta.2", 1},
		{"0.6.0-alpha", "0.6.0-beta", -1},
		{"0.6.0+build.5", "0.6.0", 0},
		{"", "0.1.0", -1},
		{"dev", "0.1.0", -1},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestAssetName(t *testing.T) {
	cases := []struct {
		version, goos, goarch string
		want                  string
		wantErr               bool
	}{
		{"0.6.0", "linux", "amd64", "kodo-0.6.0-linux-amd64.tar.gz", false},
		{"v0.6.0", "linux", "arm64", "kodo-0.6.0-linux-arm64.tar.gz", false},
		{"v0.6.0", "darwin", "arm64", "Kodo-0.6.0-macos-arm64.zip", false},
		{"V0.6.0", "darwin", "amd64", "Kodo-0.6.0-macos-amd64.zip", false},
		{"v0.6.0", "windows", "amd64", "kodo-0.6.0-windows-amd64.zip", false},
		{"v0.6.0", "linux", "386", "", true},
		{"v0.6.0", "plan9", "amd64", "", true},
		{"", "linux", "amd64", "", true},
	}
	for _, tc := range cases {
		got, err := AssetName(tc.version, tc.goos, tc.goarch)
		if tc.wantErr {
			if err == nil {
				t.Errorf("AssetName(%q,%q,%q) succeeded with %q, want error", tc.version, tc.goos, tc.goarch, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("AssetName(%q,%q,%q) = %q, %v; want %q", tc.version, tc.goos, tc.goarch, got, err, tc.want)
		}
	}
}

func TestCheckAndInstallLinux(t *testing.T) {
	bin := []byte("#!/bin/sh\necho new-binary\n")
	lib := []byte("new-ghostty-lib")
	archive := makeTarGz(t, []archiveEntry{
		{name: "kodo-0.6.0-linux-amd64/", mode: 0o755},
		{name: "kodo-0.6.0-linux-amd64/kodo", content: string(bin), mode: 0o755},
		{name: "kodo-0.6.0-linux-amd64/libghostty-vt.so", content: string(lib), mode: 0o755},
		{name: "kodo-0.6.0-linux-amd64/LICENSE", content: "MIT", mode: 0o644},
	})
	srv, _ := releaseServer(t, "v0.6.0", allPlatformAssets(archive))
	client := &Client{HTTP: srv.Client(), APIBase: srv.URL}

	ctx := context.Background()
	rel, newer, err := client.Check(ctx, "0.5.0")
	if err != nil || !newer || rel == nil || rel.Version() != "0.6.0" {
		t.Fatalf("Check(0.5.0) = %v, %v, %v; want newer release 0.6.0", rel, newer, err)
	}
	if _, newer, err := client.Check(ctx, "0.6.0"); err != nil || newer {
		t.Fatalf("Check(0.6.0) = newer %v err %v; want up to date", newer, err)
	}

	dir := t.TempDir()
	target := filepath.Join(dir, "kodo")
	if err := os.WriteFile(target, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "libghostty-vt.so"), []byte("old-lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	var progressCalls int
	var lastDone int64
	if err := client.installTo(ctx, rel, target, "linux", "amd64", func(downloaded, total int64) {
		progressCalls++
		lastDone = downloaded
		if total <= 0 {
			t.Errorf("progress total = %d, want > 0", total)
		}
	}); err != nil {
		t.Fatalf("installTo: %v", err)
	}
	if progressCalls == 0 || lastDone == 0 {
		t.Fatalf("expected download progress callbacks, got %d (last %d)", progressCalls, lastDone)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(bin) {
		t.Fatalf("installed binary = %q, want %q", got, bin)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("installed binary mode = %v, want executable", info.Mode().Perm())
	}
	gotLib, err := os.ReadFile(filepath.Join(dir, "libghostty-vt.so"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotLib) != string(lib) {
		t.Fatalf("installed lib = %q, want %q", gotLib, lib)
	}
}

func TestInstallRejectsBadChecksum(t *testing.T) {
	archive := makeZip(t, []archiveEntry{
		{name: "kodo-0.6.0-windows-amd64/kodo.exe", content: "new-exe"},
	})
	sums := "0000000000000000000000000000000000000000000000000000000000000000  kodo-0.6.0-windows-amd64.zip\n"
	assets := map[string][]byte{
		"kodo-0.6.0-windows-amd64.zip": archive,
		ChecksumAssetName:              []byte(sums),
	}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/"+Repo+"/releases/latest" {
			rel := Release{TagName: "v0.6.0"}
			for name := range assets {
				rel.Assets = append(rel.Assets, Asset{Name: name, DownloadURL: srv.URL + "/assets/" + name})
			}
			_ = json.NewEncoder(w).Encode(rel)
			return
		}
		if data, ok := assets[strings.TrimPrefix(r.URL.Path, "/assets/")]; ok {
			_, _ = w.Write(data)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	client := &Client{HTTP: srv.Client(), APIBase: srv.URL}
	rel, err := client.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "kodo.exe")
	if err := os.WriteFile(target, []byte("old-exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	err = client.installTo(context.Background(), rel, target, "windows", "amd64", nil)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("installTo err = %v, want checksum mismatch", err)
	}
	got, _ := os.ReadFile(target)
	if string(got) != "old-exe" {
		t.Fatalf("target changed despite bad checksum: %q", got)
	}
}

func TestInstallWindowsArchive(t *testing.T) {
	archive := makeZip(t, []archiveEntry{
		{name: "kodo-0.6.0-windows-amd64/kodo.exe", content: "new-exe", mode: 0o755},
		{name: "kodo-0.6.0-windows-amd64/ghostty-vt.dll", content: "new-dll", mode: 0o755},
	})
	assets := map[string][]byte{"kodo-0.6.0-windows-amd64.zip": archive}
	srv, rel := releaseServer(t, "v0.6.0", assets)
	client := &Client{HTTP: srv.Client(), APIBase: srv.URL}

	dir := t.TempDir()
	target := filepath.Join(dir, "kodo.exe")
	if err := os.WriteFile(target, []byte("old-exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ghostty-vt.dll"), []byte("old-dll"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := client.installTo(context.Background(), rel, target, "windows", "amd64", nil); err != nil {
		t.Fatalf("installTo: %v", err)
	}
	got, _ := os.ReadFile(target)
	if string(got) != "new-exe" {
		t.Fatalf("installed exe = %q", got)
	}
	gotDLL, _ := os.ReadFile(filepath.Join(dir, "ghostty-vt.dll"))
	if string(gotDLL) != "new-dll" {
		t.Fatalf("installed dll = %q", gotDLL)
	}
	leftovers, _ := filepath.Glob(filepath.Join(dir, ".*.old-*"))
	if len(leftovers) != 0 {
		t.Fatalf("expected PID-scoped backups cleaned up, found %v", leftovers)
	}
}

func TestInstallMacBundle(t *testing.T) {
	archive := makeZip(t, []archiveEntry{
		{name: "Kodo.app/Contents/Info.plist", content: "new-plist", mode: 0o644},
		{name: "Kodo.app/Contents/MacOS/kodo", content: "new-mac-binary", mode: 0o755},
		{name: "Kodo.app/Contents/Resources/libghostty-vt.dylib", content: "new-dylib", mode: 0o755},
	})
	assets := map[string][]byte{"Kodo-0.6.0-macos-arm64.zip": archive}
	srv, rel := releaseServer(t, "v0.6.0", assets)
	client := &Client{HTTP: srv.Client(), APIBase: srv.URL}

	root := t.TempDir()
	app := filepath.Join(root, "Applications", "Kodo.app")
	if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(app, "Contents", "MacOS", "kodo")
	if err := os.WriteFile(target, []byte("old-mac-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte("old-plist"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.installTo(context.Background(), rel, target, "darwin", "arm64", nil); err != nil {
		t.Fatalf("installTo: %v", err)
	}
	got, _ := os.ReadFile(target)
	if string(got) != "new-mac-binary" {
		t.Fatalf("installed mac binary = %q", got)
	}
	gotPlist, _ := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
	if string(gotPlist) != "new-plist" {
		t.Fatalf("installed Info.plist = %q", gotPlist)
	}
	gotLib, _ := os.ReadFile(filepath.Join(app, "Contents", "Resources", "libghostty-vt.dylib"))
	if string(gotLib) != "new-dylib" {
		t.Fatalf("installed dylib = %q", gotLib)
	}
	stages, _ := filepath.Glob(filepath.Join(filepath.Dir(app), ".kodo-update-*"))
	if len(stages) != 0 {
		t.Fatalf("expected staging dir removed, found %v", stages)
	}
}

func TestInstallMacPlainBinary(t *testing.T) {
	archive := makeZip(t, []archiveEntry{
		{name: "Kodo.app/Contents/MacOS/kodo", content: "new-mac-binary", mode: 0o755},
		{name: "Kodo.app/Contents/Resources/libghostty-vt.dylib", content: "new-dylib", mode: 0o755},
	})
	assets := map[string][]byte{"Kodo-0.6.0-macos-amd64.zip": archive}
	srv, rel := releaseServer(t, "v0.6.0", assets)
	client := &Client{HTTP: srv.Client(), APIBase: srv.URL}

	dir := t.TempDir()
	target := filepath.Join(dir, "kodo")
	if err := os.WriteFile(target, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := client.installTo(context.Background(), rel, target, "darwin", "amd64", nil); err != nil {
		t.Fatalf("installTo: %v", err)
	}
	got, _ := os.ReadFile(target)
	if string(got) != "new-mac-binary" {
		t.Fatalf("installed binary = %q", got)
	}
	gotLib, err := os.ReadFile(filepath.Join(dir, "libghostty-vt.dylib"))
	if err != nil {
		t.Fatalf("expected dylib next to standalone binary: %v", err)
	}
	if string(gotLib) != "new-dylib" {
		t.Fatalf("installed dylib = %q", gotLib)
	}
}

func TestExtractRejectsPathTraversal(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "evil.zip")
	if err := os.WriteFile(zipPath, makeZip(t, []archiveEntry{{name: "../escaped.txt", content: "nope"}}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := extractArchive(zipPath, filepath.Join(dir, "out")); err == nil {
		t.Fatal("expected traversal archive to fail")
	}
	if _, err := os.Stat(filepath.Join(dir, "escaped.txt")); !os.IsNotExist(err) {
		t.Fatalf("archive wrote outside destination: %v", err)
	}

	tarPath := filepath.Join(dir, "evil.tar.gz")
	if err := os.WriteFile(tarPath, makeTarGz(t, []archiveEntry{{name: "../escaped2.txt", content: "nope"}}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := extractArchive(tarPath, filepath.Join(dir, "out2")); err == nil {
		t.Fatal("expected traversal tar to fail")
	}
	if _, err := os.Stat(filepath.Join(dir, "escaped2.txt")); !os.IsNotExist(err) {
		t.Fatalf("tar wrote outside destination: %v", err)
	}
}

func TestExtractRejectsChainedSymlinks(t *testing.T) {
	dir := t.TempDir()
	tarData := makeTarGz(t, []archiveEntry{
		{name: "a/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "a/up", typeflag: tar.TypeSymlink, linkname: "..", mode: 0o777},
		{name: "a/up/esc", typeflag: tar.TypeSymlink, linkname: "..", mode: 0o777},
		{name: "a/up/esc/pwned", content: "escaped", mode: 0o644},
	})
	tarPath := filepath.Join(dir, "chain.tar.gz")
	if err := os.WriteFile(tarPath, tarData, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := extractArchive(tarPath, filepath.Join(dir, "tarout")); err == nil {
		t.Fatal("expected chained symlink tar.gz to fail")
	}
	if _, err := os.Stat(filepath.Join(dir, "pwned")); !os.IsNotExist(err) {
		t.Fatalf("tar symlink chain escaped: %v", err)
	}

	zipData := makeZip(t, []archiveEntry{
		{name: "a/", typeflag: tar.TypeDir, mode: os.ModeDir | 0o755},
		{name: "a/up", mode: os.ModeSymlink | 0o777, linkname: ".."},
		{name: "a/up/esc", mode: os.ModeSymlink | 0o777, linkname: ".."},
		{name: "a/up/esc/pwned2", content: "escaped", mode: 0o644},
	})
	zipPath := filepath.Join(dir, "chain.zip")
	if err := os.WriteFile(zipPath, zipData, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := extractArchive(zipPath, filepath.Join(dir, "zipout")); err == nil {
		t.Fatal("expected chained symlink zip to fail")
	}
	if _, err := os.Stat(filepath.Join(dir, "pwned2")); !os.IsNotExist(err) {
		t.Fatalf("zip symlink chain escaped: %v", err)
	}
}

func TestExtractAcceptsDotRootTarGz(t *testing.T) {
	dir := t.TempDir()
	tarData := makeTarGz(t, []archiveEntry{
		{name: "./", typeflag: tar.TypeDir, mode: 0o755},
		{name: "./kodo", content: "ok-bin", mode: 0o755},
	})
	tarPath := filepath.Join(dir, "dot.tar.gz")
	if err := os.WriteFile(tarPath, tarData, 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	if err := extractArchive(tarPath, out); err != nil {
		t.Fatalf("extractArchive dot root: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(out, "kodo"))
	if err != nil || string(got) != "ok-bin" {
		t.Fatalf("extracted kodo = %q, %v", got, err)
	}
}

func TestExtractEnforcesMaxSize(t *testing.T) {
	prev := maxExtractedBytes
	maxExtractedBytes = 64
	t.Cleanup(func() { maxExtractedBytes = prev })

	dir := t.TempDir()
	big := strings.Repeat("A", 128)
	zipPath := filepath.Join(dir, "bomb.zip")
	if err := os.WriteFile(zipPath, makeZip(t, []archiveEntry{{name: "big.bin", content: big}}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := extractArchive(zipPath, filepath.Join(dir, "zipout")); err == nil || !strings.Contains(err.Error(), "maximum size") {
		t.Fatalf("zip extract err = %v, want maximum size error", err)
	}

	tarPath := filepath.Join(dir, "bomb.tar.gz")
	if err := os.WriteFile(tarPath, makeTarGz(t, []archiveEntry{{name: "big.bin", content: big}}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := extractArchive(tarPath, filepath.Join(dir, "tarout")); err == nil || !strings.Contains(err.Error(), "maximum size") {
		t.Fatalf("tar extract err = %v, want maximum size error", err)
	}
}

func TestValidateURLAndRedirects(t *testing.T) {
	if err := validateURL("http://example.com/a.tar.gz", false); err == nil {
		t.Fatal("expected non-HTTPS URL rejected")
	}
	if err := validateURL("http://example.com/a.tar.gz", true); err == nil {
		t.Fatal("expected non-loopback HTTP rejected even with allowLoopbackHTTP")
	}
	if err := validateURL("file:///etc/passwd", true); err == nil {
		t.Fatal("expected file:// URL rejected")
	}
	if err := validateURL("http://127.0.0.1:8080/asset", true); err != nil {
		t.Fatalf("expected loopback HTTP allowed when allowLoopbackHTTP=true: %v", err)
	}

	// Simulate an HTTPS->HTTP redirect to a non-loopback host.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/evil.tar.gz", http.StatusFound)
	}))
	defer srv.Close()

	client := &Client{HTTP: srv.Client(), APIBase: srv.URL}
	err := client.download(context.Background(), srv.URL+"/start", filepath.Join(t.TempDir(), "out"), strings.Repeat("a", 64), nil)
	if err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("download redirect err = %v, want refused redirect", err)
	}
}

func TestDownloadStallTimeout(t *testing.T) {
	prev := downloadStallTimeout
	downloadStallTimeout = 80 * time.Millisecond
	t.Cleanup(func() { downloadStallTimeout = prev })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1024")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("x"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	client := &Client{HTTP: srv.Client(), APIBase: srv.URL}
	start := time.Now()
	err := client.download(context.Background(), srv.URL+"/stall", filepath.Join(t.TempDir(), "out"), strings.Repeat("a", 64), nil)
	if err == nil || !strings.Contains(err.Error(), "stalled") {
		t.Fatalf("download stall err = %v, want stalled error", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("download stall took too long: %v", time.Since(start))
	}
}

func TestEnclosingAppBundle(t *testing.T) {
	root := t.TempDir()
	// Non-bundle binary nested inside a directory ending in ".app" must NOT match.
	fake := filepath.Join(root, "work", "my-web.app", "bin", "kodo")
	if err := os.MkdirAll(filepath.Dir(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fake, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if app, ok := enclosingAppBundle(fake); ok {
		t.Fatalf("enclosingAppBundle(%q) = %q, want false", fake, app)
	}

	// Missing Info.plist must NOT match.
	app := filepath.Join(root, "Kodo.app")
	exe := filepath.Join(app, "Contents", "MacOS", "kodo")
	if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, ok := enclosingAppBundle(exe); ok {
		t.Fatalf("enclosingAppBundle without Info.plist = %q, want false", got)
	}

	// Exact bundle layout with Info.plist matches.
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte("plist"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, ok := enclosingAppBundle(exe)
	if !ok || got != app {
		t.Fatalf("enclosingAppBundle(%q) = %q, %v; want %q, true", exe, got, ok, app)
	}
}

func TestFindAppBundleIgnoresMacOSX(t *testing.T) {
	root := t.TempDir()
	meta := filepath.Join(root, "__MACOSX", "Kodo.app", "Contents", "MacOS")
	real := filepath.Join(root, "Kodo.app", "Contents", "MacOS")
	if err := os.MkdirAll(meta, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(meta, "kodo"), []byte("junk"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "kodo"), []byte("real"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, ok := findAppBundle(root)
	want := filepath.Join(root, "Kodo.app")
	if !ok || got != want {
		t.Fatalf("findAppBundle = %q, %v; want %q, true", got, ok, want)
	}
}

func TestInstallFailsBeforeDownloadIfReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("read-only chmod check requires non-root Unix")
	}
	var assetHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assetHits.Add(1)
		http.Error(w, "should not download", http.StatusInternalServerError)
	}))
	defer srv.Close()

	dir := t.TempDir()
	target := filepath.Join(dir, "kodo")
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	assetName, err := AssetName("0.6.0", "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	rel := &Release{
		TagName: "v0.6.0",
		Assets: []Asset{
			{Name: assetName, DownloadURL: srv.URL + "/" + assetName},
			{Name: ChecksumAssetName, DownloadURL: srv.URL + "/" + ChecksumAssetName},
		},
	}
	client := &Client{HTTP: srv.Client(), APIBase: srv.URL}
	err = client.installTo(context.Background(), rel, target, "linux", "amd64", nil)
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("installTo err = %v, want os.ErrPermission", err)
	}
	if assetHits.Load() != 0 {
		t.Fatalf("expected 0 HTTP requests for read-only dir, got %d", assetHits.Load())
	}
}

func TestInstallFilesRollsBackSidecar(t *testing.T) {
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	newLib := filepath.Join(srcDir, "libghostty-vt.so")
	newExe := filepath.Join(srcDir, "kodo")
	if err := os.WriteFile(newLib, []byte("new-lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newExe, []byte("new-exe"), 0o755); err != nil {
		t.Fatal(err)
	}

	dstLib := filepath.Join(dstDir, "libghostty-vt.so")
	if err := os.WriteFile(dstLib, []byte("old-lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Make dstExe a non-empty directory so os.Rename(file, dstExe) fails.
	dstExe := filepath.Join(dstDir, "kodo")
	if err := os.MkdirAll(filepath.Join(dstExe, "block"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dstExe, "block", "keep"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := installFiles([]fileSpec{
		{src: newLib, dst: dstLib, perm: 0o755},
		{src: newExe, dst: dstExe, perm: 0o755},
	}, "linux")
	if err == nil {
		t.Fatal("expected installFiles to fail when binary target is a directory")
	}
	gotLib, err := os.ReadFile(dstLib)
	if err != nil {
		t.Fatalf("read rolled-back lib: %v", err)
	}
	if string(gotLib) != "old-lib" {
		t.Fatalf("sidecar lib was not rolled back: got %q, want old-lib", gotLib)
	}
}

func TestCleanupOldPIDScoped(t *testing.T) {
	dir := t.TempDir()
	myPID := 4242
	remove := []string{
		".kodo.exe.old-99999",
		".ghostty-vt.dll.old-99999",
		".ghostty-vt.dll.old-99999-1",
		"kodo.exe.old",
		"ghostty-vt.dll.old",
	}
	keep := []string{
		fmt.Sprintf(".kodo.exe.old-%d", myPID),
		fmt.Sprintf(".ghostty-vt.dll.old-%d", myPID),
		"notes.txt",
	}
	for _, name := range append(append([]string(nil), remove...), keep...) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cleanupOldInDir(dir, "kodo.exe", myPID)
	for _, name := range remove {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("expected %s removed, stat err = %v", name, err)
		}
	}
	for _, name := range keep {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("expected %s kept, stat err = %v", name, err)
		}
	}
}

func TestCheckValidationETagAndRateLimit(t *testing.T) {
	ctx := context.Background()

	// 1. Missing platform asset & missing SHA256SUMS.txt.
	assetName, err := AssetName("0.6.0", runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Fatal(err)
	}
	var currentRel Release
	var mode atomic.Int32
	var etagHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode.Load() {
		case 0, 1, 2:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(currentRel)
		case 3:
			etagHits.Add(1)
			if r.Header.Get("If-None-Match") == `"abc123"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"abc123"`)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(currentRel)
		case 4:
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", "1767052800")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"API rate limit exceeded for 1.2.3.4"}`))
		case 5:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"bad credentials"}`))
		}
	}))
	defer srv.Close()

	client := &Client{HTTP: srv.Client(), APIBase: srv.URL}

	// Missing platform asset.
	mode.Store(0)
	currentRel = Release{
		TagName: "v0.6.0",
		Assets:  []Asset{{Name: ChecksumAssetName, DownloadURL: srv.URL + "/sums"}},
	}
	if _, newer, err := client.Check(ctx, "0.5.1"); err == nil || newer {
		t.Fatalf("expected missing platform asset error, got newer=%v err=%v", newer, err)
	}

	// Missing SHA256SUMS.txt.
	mode.Store(1)
	currentRel = Release{
		TagName: "v0.6.0",
		Assets:  []Asset{{Name: assetName, DownloadURL: srv.URL + "/asset"}},
	}
	if _, newer, err := client.Check(ctx, "0.5.1"); err == nil || newer {
		t.Fatalf("expected missing checksum asset error, got newer=%v err=%v", newer, err)
	}

	// Draft release rejected.
	mode.Store(2)
	currentRel = Release{TagName: "v0.6.0", Draft: true}
	if _, err := client.Latest(ctx); err == nil {
		t.Fatal("expected draft release rejected")
	}

	// Dev version returns ErrDevBuild plus release metadata.
	mode.Store(3)
	currentRel = Release{
		TagName: "v0.6.0",
		Assets: []Asset{
			{Name: assetName, DownloadURL: srv.URL + "/asset"},
			{Name: ChecksumAssetName, DownloadURL: srv.URL + "/sums"},
		},
	}
	rel, newer, err := client.Check(ctx, "dev")
	if !errors.Is(err, ErrDevBuild) || newer || rel == nil || rel.Version() != "0.6.0" {
		t.Fatalf("Check(dev) = rel:%v newer:%v err:%v; want ErrDevBuild with rel v0.6.0", rel, newer, err)
	}
	// Second fetch should hit 304 Not Modified and return cached release.
	rel2, err := client.Latest(ctx)
	if err != nil || rel2.Version() != "0.6.0" || etagHits.Load() != 2 {
		t.Fatalf("ETag cached Latest = rel:%v err:%v hits:%d", rel2, err, etagHits.Load())
	}

	// Rate limit formatting.
	mode.Store(4)
	_, err = client.Latest(ctx)
	if err == nil || !strings.Contains(err.Error(), "rate limit exceeded") || strings.Contains(err.Error(), "{") {
		t.Fatalf("rate limit error = %v, want clean message without JSON", err)
	}

	// Generic API JSON message formatting.
	mode.Store(5)
	_, err = client.Latest(ctx)
	if err == nil || !strings.Contains(err.Error(), "bad credentials") || strings.Contains(err.Error(), "{") {
		t.Fatalf("API error = %v, want parsed message without JSON", err)
	}
}

func TestCheckHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rate limited", http.StatusForbidden)
	}))
	defer srv.Close()
	client := &Client{HTTP: srv.Client(), APIBase: srv.URL}
	if _, _, err := client.Check(context.Background(), "0.5.0"); err == nil {
		t.Fatal("expected HTTP error from Check")
	}
	if _, err := client.Latest(context.Background()); err == nil {
		t.Fatal("expected HTTP error from Latest")
	}
}

func TestParseChecksums(t *testing.T) {
	sum := strings.Repeat("a", 64)
	data := fmt.Sprintf("# comment\n%s  kodo-0.6.0-linux-amd64.tar.gz\n%s *Kodo-0.6.0-macos-arm64.zip\nnot-a-hash  foo\n", sum, sum)
	got := parseChecksums([]byte(data))
	if got["kodo-0.6.0-linux-amd64.tar.gz"] != sum {
		t.Fatalf("missing linux checksum: %v", got)
	}
	if got["Kodo-0.6.0-macos-arm64.zip"] != sum {
		t.Fatalf("missing mac checksum (binary marker): %v", got)
	}
	if _, ok := got["foo"]; ok {
		t.Fatalf("invalid line parsed: %v", got)
	}
}

func TestStageBundlePostExitSwap(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell post-exit swap helper is Unix-only")
	}
	root := t.TempDir()
	target := filepath.Join(root, "Kodo.app")
	newBundle := filepath.Join(root, "new", "Kodo.app")
	if err := os.MkdirAll(filepath.Join(target, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "Contents", "MacOS", "kodo"), []byte("old-app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(newBundle, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newBundle, "Contents", "MacOS", "kodo"), []byte("new-app"), 0o755); err != nil {
		t.Fatal(err)
	}

	sleeper := exec.Command("sleep", "0.25")
	if err := sleeper.Start(); err != nil {
		t.Fatal(err)
	}
	if err := stageBundleForPID(target, newBundle, sleeper.Process.Pid); err != nil {
		_ = sleeper.Process.Kill()
		_ = sleeper.Wait()
		t.Fatalf("stageBundleForPID: %v", err)
	}
	t.Cleanup(func() {
		if old := pendingStagedBundle.Swap(nil); old != nil {
			_ = old.helper.Process.Kill()
			_ = old.helper.Wait()
			_ = os.RemoveAll(old.work)
		}
	})

	// While sleeper is alive, target must still hold old-app.
	before, err := os.ReadFile(filepath.Join(target, "Contents", "MacOS", "kodo"))
	if err != nil || string(before) != "old-app" {
		t.Fatalf("target changed before PID exit: %q, %v", before, err)
	}
	if err := sleeper.Wait(); err != nil {
		t.Fatalf("sleeper wait: %v", err)
	}

	p := pendingStagedBundle.Swap(nil)
	if p == nil {
		t.Fatal("expected pendingStagedBundle to be set")
	}
	if err := p.helper.Wait(); err != nil {
		t.Fatalf("swap helper failed: %v", err)
	}
	after, err := os.ReadFile(filepath.Join(target, "Contents", "MacOS", "kodo"))
	if err != nil || string(after) != "new-app" {
		t.Fatalf("target after swap = %q, %v; want new-app", after, err)
	}
	if _, err := os.Stat(p.work); !os.IsNotExist(err) {
		t.Fatalf("expected staging workdir %s cleaned up, stat err = %v", p.work, err)
	}
}
