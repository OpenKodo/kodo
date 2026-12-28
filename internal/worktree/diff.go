package worktree

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type DiffLineKind int

const (
	DiffContext DiffLineKind = iota
	DiffAdd
	DiffDel
	DiffEmpty
	DiffHunk
)

type SideBySideRow struct {
	LeftNo    int
	LeftText  string
	LeftKind  DiffLineKind
	RightNo   int
	RightText string
	RightKind DiffLineKind
}

type FileDiff struct {
	Path       string
	Status     string // "M", "A", "D"
	Insertions int
	Deletions  int
	RawUnified string
	Rows       []SideBySideRow
}

// ParseSideBySideDiff parses `git diff HEAD --no-color -U3` plus untracked text files into structured Side-by-Side rows.
func ParseSideBySideDiff(dir string) []FileDiff {
	if !IsGitRepo(dir) {
		return nil
	}
	raw, err := runGit(dir, "diff", "HEAD", "--no-color", "-U3")
	if err != nil {
		raw, _ = runGit(dir, "diff", "--no-color", "-U3")
	}
	var files []FileDiff
	seen := map[string]bool{}
	if strings.TrimSpace(raw) != "" {
		files = ParseUnifiedString(raw)
		for _, f := range files {
			seen[f.Path] = true
		}
	}

	// Synthesize additions diff for newly created untracked files
	if untracked, err := runGit(dir, "ls-files", "--others", "--exclude-standard"); err == nil {
		for _, rel := range strings.Split(strings.TrimSpace(untracked), "\n") {
			rel = strings.TrimSpace(rel)
			if rel == "" || seen[rel] || strings.HasPrefix(rel, ".kodo-worktrees/") {
				continue
			}
			if fd, ok := buildUntrackedFileDiff(dir, rel); ok {
				files = append(files, fd)
			}
		}
	}
	return files
}

func buildUntrackedFileDiff(dir, rel string) (FileDiff, bool) {
	full := filepath.Join(dir, rel)
	info, err := os.Stat(full)
	if err != nil || info.IsDir() || info.Size() > 128*1024 {
		return FileDiff{}, false
	}
	data, err := os.ReadFile(full)
	if err != nil || bytes.IndexByte(data, 0) >= 0 {
		return FileDiff{}, false
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(data) == 0 {
		lines = nil
	}
	fd := FileDiff{
		Path:       rel,
		Status:     "A",
		Insertions: len(lines),
	}
	var raw strings.Builder
	fmt.Fprintf(&raw, "diff --git a/%s b/%s\nnew file mode 100644\n--- /dev/null\n+++ b/%s\n@@ -0,0 +1,%d @@\n", rel, rel, rel, len(lines))
	if len(lines) > 0 {
		fd.Rows = append(fd.Rows, SideBySideRow{
			LeftText:  fmt.Sprintf("@@ -0,0 +1,%d @@ (new file)", len(lines)),
			RightText: fmt.Sprintf("@@ -0,0 +1,%d @@ (new file)", len(lines)),
			LeftKind:  DiffHunk,
			RightKind: DiffHunk,
		})
	}
	for i, l := range lines {
		raw.WriteString("+" + l + "\n")
		fd.Rows = append(fd.Rows, SideBySideRow{
			LeftKind:  DiffEmpty,
			RightNo:   i + 1,
			RightText: l,
			RightKind: DiffAdd,
		})
	}
	fd.RawUnified = raw.String()
	return fd, true
}

func ParseUnifiedString(raw string) []FileDiff {
	var files []FileDiff
	chunks := strings.Split(raw, "diff --git ")
	for _, chunk := range chunks {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}
		lines := strings.Split(chunk, "\n")
		path := extractDiffPath(lines)
		status := "M"
		for _, l := range lines {
			if strings.HasPrefix(l, "new file mode") {
				status = "A"
				break
			}
			if strings.HasPrefix(l, "deleted file mode") {
				status = "D"
				break
			}
		}
		fd := FileDiff{
			Path:       path,
			Status:     status,
			RawUnified: "diff --git " + chunk,
		}

		var leftNo, rightNo int
		var pendingDel []string
		var pendingDelNo []int
		var pendingAdd []string
		var pendingAddNo []int

		flushPending := func() {
			n := len(pendingDel)
			if len(pendingAdd) > n {
				n = len(pendingAdd)
			}
			for i := 0; i < n; i++ {
				row := SideBySideRow{LeftKind: DiffEmpty, RightKind: DiffEmpty}
				if i < len(pendingDel) {
					row.LeftNo = pendingDelNo[i]
					row.LeftText = pendingDel[i]
					row.LeftKind = DiffDel
				}
				if i < len(pendingAdd) {
					row.RightNo = pendingAddNo[i]
					row.RightText = pendingAdd[i]
					row.RightKind = DiffAdd
				}
				fd.Rows = append(fd.Rows, row)
			}
			pendingDel = pendingDel[:0]
			pendingDelNo = pendingDelNo[:0]
			pendingAdd = pendingAdd[:0]
			pendingAddNo = pendingAddNo[:0]
		}

		inHunk := false
		for _, line := range lines {
			if strings.HasPrefix(line, "@@ ") {
				flushPending()
				inHunk = true
				leftNo, rightNo = parseHunkHeader(line)
				fd.Rows = append(fd.Rows, SideBySideRow{
					LeftText:  line,
					RightText: line,
					LeftKind:  DiffHunk,
					RightKind: DiffHunk,
				})
				continue
			}
			if !inHunk {
				continue
			}
			if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
				fd.Deletions++
				pendingDel = append(pendingDel, line[1:])
				pendingDelNo = append(pendingDelNo, leftNo)
				leftNo++
			} else if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
				fd.Insertions++
				pendingAdd = append(pendingAdd, line[1:])
				pendingAddNo = append(pendingAddNo, rightNo)
				rightNo++
			} else if strings.HasPrefix(line, " ") {
				flushPending()
				fd.Rows = append(fd.Rows, SideBySideRow{
					LeftNo:    leftNo,
					LeftText:  line[1:],
					LeftKind:  DiffContext,
					RightNo:   rightNo,
					RightText: line[1:],
					RightKind: DiffContext,
				})
				leftNo++
				rightNo++
			}
		}
		flushPending()
		files = append(files, fd)
	}
	return files
}

func extractDiffPath(lines []string) string {
	for _, l := range lines {
		if strings.HasPrefix(l, "+++ b/") {
			return strings.TrimPrefix(l, "+++ b/")
		}
	}
	for _, l := range lines {
		if strings.HasPrefix(l, "--- a/") {
			return strings.TrimPrefix(l, "--- a/")
		}
	}
	if len(lines) > 0 {
		parts := strings.Fields(lines[0])
		if len(parts) >= 2 {
			return strings.TrimPrefix(parts[1], "b/")
		}
	}
	return "unknown"
}

func parseHunkHeader(h string) (int, int) {
	parts := strings.Fields(h)
	lNo, rNo := 1, 1
	if len(parts) >= 3 {
		lPart := strings.TrimPrefix(parts[1], "-")
		if idx := strings.IndexByte(lPart, ','); idx > 0 {
			lPart = lPart[:idx]
		}
		if v, err := strconv.Atoi(lPart); err == nil {
			lNo = v
		}
		rPart := strings.TrimPrefix(parts[2], "+")
		if idx := strings.IndexByte(rPart, ','); idx > 0 {
			rPart = rPart[:idx]
		}
		if v, err := strconv.Atoi(rPart); err == nil {
			rNo = v
		}
	}
	return lNo, rNo
}
