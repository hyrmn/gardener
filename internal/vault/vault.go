// Package vault loads Markdown notes from an Obsidian-style vault.
package vault

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Frontmatter struct {
	Tags      []string
	BodyStart int
}

type Note struct {
	Path        string
	Title       string
	ModTime     time.Time
	Content     []byte
	Frontmatter Frontmatter
}

// Walk collects all Markdown notes under root, sorted by vault-relative path.
// Dot directories and symlinks are skipped; the root itself is never skipped.
func Walk(root string) ([]Note, error) {
	var notes []Note
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("walk %s: %w", path, err)
		}
		if d.IsDir() {
			if path == root {
				return nil
			}
			if d.Type()&fs.ModeSymlink != 0 || strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(d.Name()), ".md") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("stat %s: %w", path, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return fmt.Errorf("rel %s: %w", path, err)
		}
		note, err := Parse(filepath.ToSlash(rel), info.ModTime(), data)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		notes = append(notes, note)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(notes, func(i, j int) bool { return notes[i].Path < notes[j].Path })
	return notes, nil
}

// Parse normalizes raw note bytes and extracts frontmatter tags and the title.
func Parse(path string, modTime time.Time, raw []byte) (Note, error) {
	content := normalize(bytes.TrimPrefix(raw, []byte("\xEF\xBB\xBF")))
	lines := strings.Split(string(content), "\n")
	fm := Frontmatter{BodyStart: 0}
	if len(lines) > 0 && strings.TrimRight(lines[0], " \t") == "---" {
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				fm.BodyStart = i + 1
				fm.Tags = frontmatterTags(lines[1:i])
				break
			}
		}
	}
	return Note{
		Path:        path,
		Title:       title(lines, fm.BodyStart, path),
		ModTime:     modTime,
		Content:     content,
		Frontmatter: fm,
	}, nil
}

func normalize(b []byte) []byte {
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	return bytes.ReplaceAll(b, []byte("\r"), []byte("\n"))
}

func frontmatterTags(block []string) []string {
	var m map[string]any
	if err := yaml.Unmarshal([]byte(strings.Join(block, "\n")), &m); err != nil {
		return nil
	}
	var tags []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		tags = append(tags, s)
	}
	addValue := func(v any) {
		switch t := v.(type) {
		case string:
			for _, part := range strings.Split(t, ",") {
				for _, f := range strings.Fields(part) {
					add(f)
				}
			}
		case []string:
			for _, s := range t {
				add(s)
			}
		case []any:
			for _, e := range t {
				if s, ok := e.(string); ok {
					add(s)
				}
			}
		}
	}
	addValue(m["tags"])
	addValue(m["tag"])
	return tags
}

// title returns the first body H1 outside fenced code, else the filename stem.
func title(lines []string, bodyStart int, path string) string {
	inFence := false
	var fenceChar byte
	fenceLen := 0
	for i := bodyStart; i < len(lines); i++ {
		if c, n := fenceRun(lines[i]); c != 0 {
			if inFence {
				if c == fenceChar && n >= fenceLen {
					inFence = false
				}
			} else {
				inFence, fenceChar, fenceLen = true, c, n
			}
			continue
		}
		if inFence {
			continue
		}
		if len(lines[i]) >= 3 && lines[i][0] == '#' && (lines[i][1] == ' ' || lines[i][1] == '\t') {
			if t := strings.TrimSpace(lines[i][1:]); t != "" {
				return t
			}
		}
	}
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// fenceRun reports the fenced-code marker char and run length of a line, or 0.
func fenceRun(line string) (byte, int) {
	t := strings.TrimSpace(line)
	var c byte
	switch {
	case strings.HasPrefix(t, "```"):
		c = '`'
	case strings.HasPrefix(t, "~~~"):
		c = '~'
	default:
		return 0, 0
	}
	n := 0
	for n < len(t) && t[n] == c {
		n++
	}
	return c, n
}
