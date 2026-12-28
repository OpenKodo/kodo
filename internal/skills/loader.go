package skills

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

type Skill struct {
	Name        string
	Description string
	Path        string
	Source      string // "project" | "agents" | "claude" | "codex"
	Enabled     bool
}

type SourceOptions struct {
	ProjectDir     bool
	AgentsDir      bool
	ClaudeDir      bool
	CodexDir       bool
	DisabledSkills []string
}

// Discover scans standard workspace and global skill directories for SKILL.md files (enabled skills only).
func Discover(workspace string) []Skill {
	all := DiscoverAll(workspace, SourceOptions{
		ProjectDir: true,
		AgentsDir:  true,
		ClaudeDir:  true,
		CodexDir:   true,
	})
	var enabled []Skill
	for _, s := range all {
		if s.Enabled {
			enabled = append(enabled, s)
		}
	}
	return enabled
}

// DiscoverAll scans configured skill roots and tags each skill with its origin source and enabled status.
func DiscoverAll(workspace string, opts SourceOptions) []Skill {
	home, _ := os.UserHomeDir()
	type rootSpec struct {
		path   string
		source string
	}
	var roots []rootSpec
	if opts.ProjectDir && workspace != "" {
		roots = append(roots,
			rootSpec{filepath.Join(workspace, ".agents", "skills"), "project"},
			rootSpec{filepath.Join(workspace, "skills"), "project"},
			rootSpec{filepath.Join(workspace, ".claude", "skills"), "project"},
		)
	}
	if home != "" {
		if opts.AgentsDir {
			roots = append(roots, rootSpec{filepath.Join(home, ".agents", "skills"), "agents"})
		}
		if opts.ClaudeDir {
			roots = append(roots, rootSpec{filepath.Join(home, ".claude", "skills"), "claude"})
		}
		if opts.CodexDir {
			roots = append(roots, rootSpec{filepath.Join(home, ".codex", "skills"), "codex"})
		}
	}

	seen := map[string]bool{}
	var out []Skill

	realWorkspace := ""
	if workspace != "" {
		if absWS, err := filepath.Abs(workspace); err == nil {
			if resolvedWS, err := filepath.EvalSymlinks(absWS); err == nil {
				realWorkspace = resolvedWS
			} else {
				realWorkspace = absWS
			}
		}
	}

	for _, r := range roots {
		entries, err := os.ReadDir(r.path)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			skillFile := filepath.Join(r.path, e.Name(), "SKILL.md")
			resolvedSkill, err := filepath.EvalSymlinks(skillFile)
			if err != nil {
				continue
			}
			if r.source == "project" && realWorkspace != "" {
				if resolvedSkill != realWorkspace && !strings.HasPrefix(resolvedSkill, realWorkspace+string(filepath.Separator)) {
					continue
				}
			}
			if _, err := os.Stat(resolvedSkill); err != nil {
				continue
			}
			name, desc := parseFrontmatter(resolvedSkill, e.Name())
			if seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, Skill{
				Name:        name,
				Description: desc,
				Path:        resolvedSkill,
				Source:      r.source,
				Enabled:     !slices.Contains(opts.DisabledSkills, name),
			})
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func ReadBody(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

func parseFrontmatter(path, fallbackName string) (string, string) {
	f, err := os.Open(path)
	if err != nil {
		return fallbackName, ""
	}
	defer f.Close()

	name := fallbackName
	var descParts []string
	readingDescBlock := false

	scanner := bufio.NewScanner(f)
	inFM := false
	lineNo := 0
	for scanner.Scan() && lineNo < 45 {
		lineNo++
		raw := scanner.Text()
		trimmed := strings.TrimSpace(raw)
		if trimmed == "---" {
			if !inFM {
				inFM = true
				continue
			}
			break
		}
		if !inFM {
			continue
		}

		// Handle YAML folded/literal block scalars under description: > or |
		if readingDescBlock {
			if strings.HasPrefix(raw, " ") || strings.HasPrefix(raw, "\t") {
				if trimmed != "" {
					descParts = append(descParts, trimmed)
				}
				continue
			}
			readingDescBlock = false
		}

		if strings.HasPrefix(trimmed, "name:") {
			v := strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "name:")), `"'`)
			if v != "" {
				name = v
			}
		} else if strings.HasPrefix(trimmed, "description:") {
			v := strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "description:")), `"'`)
			if v == "" || v == ">" || v == ">-" || v == "|+" || v == "|" || v == "|-" || v == ">+" {
				readingDescBlock = true
			} else {
				descParts = []string{v}
			}
		}
	}

	desc := strings.Join(descParts, " ")
	if runes := []rune(desc); len(runes) > 102 {
		desc = string(runes[:102]) + "…"
	}
	return name, desc
}
