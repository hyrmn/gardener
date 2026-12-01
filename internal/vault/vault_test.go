package vault

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	mod := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		name        string
		path        string
		raw         string
		wantTitle   string
		wantTags    []string
		wantBody    int
		wantContent string
	}{
		{
			name:        "BOM stripped",
			path:        "a.md",
			raw:         "\xEF\xBB\xBF# Title\n",
			wantTitle:   "Title",
			wantContent: "# Title\n",
		},
		{
			name:        "CRLF and lone CR normalized",
			path:        "a.md",
			raw:         "one\r\ntwo\rthree\n",
			wantTitle:   "a",
			wantContent: "one\ntwo\nthree\n",
		},
		{
			name:        "frontmatter flow list",
			path:        "a.md",
			raw:         "---\ntags: [alpha, beta]\n---\n# Hub\n",
			wantTitle:   "Hub",
			wantTags:    []string{"alpha", "beta"},
			wantBody:    3,
			wantContent: "---\ntags: [alpha, beta]\n---\n# Hub\n",
		},
		{
			name:      "frontmatter block list",
			path:      "a.md",
			raw:       "---\ntags:\n  - one\n  - two\n---\n# T\n",
			wantTitle: "T",
			wantTags:  []string{"one", "two"},
			wantBody:  5,
		},
		{
			name:      "scalar tag string split on commas and whitespace",
			path:      "file.md",
			raw:       "---\ntags: a, b c\n---\n\nbody\n",
			wantTitle: "file",
			wantTags:  []string{"a", "b", "c"},
			wantBody:  3,
		},
		{
			name:      "mixed list drops non-strings",
			path:      "a.md",
			raw:       "---\ntags:\n  - one\n  - 2\n  - three\n---\n",
			wantTitle: "a",
			wantTags:  []string{"one", "three"},
			wantBody:  6,
		},
		{
			name:      "malformed YAML leaves BodyStart consumed",
			path:      "a.md",
			raw:       "---\ntags: [unclosed\n---\n# T\n",
			wantTitle: "T",
			wantTags:  nil,
			wantBody:  3,
		},
		{
			name:      "tag singular key",
			path:      "solo.md",
			raw:       "---\ntag: solo\n---\n",
			wantTitle: "solo",
			wantTags:  []string{"solo"},
			wantBody:  3,
		},
		{
			name:      "no closing delimiter means no frontmatter",
			path:      "stem.md",
			raw:       "---\ntags: [x]\nplain body\n",
			wantTitle: "stem",
			wantTags:  nil,
			wantBody:  0,
		},
		{
			name:      "no frontmatter at all",
			path:      "a.md",
			raw:       "# Direct\n",
			wantTitle: "Direct",
			wantTags:  nil,
			wantBody:  0,
		},
		{
			name:      "title from first body H1 after frontmatter",
			path:      "a.md",
			raw:       "---\ntags: []\n---\n# Real\n",
			wantTitle: "Real",
			wantTags:  nil,
			wantBody:  3,
		},
		{
			name:      "title inside fence ignored",
			path:      "a.md",
			raw:       "---\n---\n~~~md\n# Fake\n~~~~~~\n# Real\n",
			wantTitle: "Real",
			wantBody:  2,
		},
		{
			name:      "H2 is not a title",
			path:      "a.md",
			raw:       "## Sub\n# Real\n",
			wantTitle: "Real",
		},
		{
			name:      "H2 alone falls back to stem",
			path:      "sub/nested.md",
			raw:       "## Sub\n",
			wantTitle: "nested",
		},
		{
			name:      "fence with no close hides rest of body",
			path:      "note.md",
			raw:       "```\n# Hidden\n",
			wantTitle: "note",
		},
		{
			name:      "H1 text trimmed",
			path:      "a.md",
			raw:       "#   Spaced  \n",
			wantTitle: "Spaced",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			note, err := Parse(tt.path, mod, []byte(tt.raw))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if note.Path != tt.path {
				t.Errorf("Path = %q, want %q", note.Path, tt.path)
			}
			if note.Title != tt.wantTitle {
				t.Errorf("Title = %q, want %q", note.Title, tt.wantTitle)
			}
			if !reflect.DeepEqual(note.Frontmatter.Tags, tt.wantTags) {
				t.Errorf("Tags = %q, want %q", note.Frontmatter.Tags, tt.wantTags)
			}
			if note.Frontmatter.BodyStart != tt.wantBody {
				t.Errorf("BodyStart = %d, want %d", note.Frontmatter.BodyStart, tt.wantBody)
			}
			wantContent := tt.wantContent
			if wantContent == "" {
				wantContent = tt.raw
			}
			if string(note.Content) != wantContent {
				t.Errorf("Content = %q, want %q", note.Content, wantContent)
			}
			if !note.ModTime.Equal(mod) {
				t.Errorf("ModTime = %v, want %v", note.ModTime, mod)
			}
		})
	}
}

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWalk(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "b.md", "# B")
	writeFile(t, root, "a.md", "# A")
	writeFile(t, root, "sub/nested.md", "---\ntags: [x]\n---\n# N")
	writeFile(t, root, "sub/UPPER.MD", "# U")
	writeFile(t, root, ".hidden/skip.md", "# skip")
	writeFile(t, root, "note.txt", "plain")

	target := filepath.Join(t.TempDir(), "target.md")
	if err := os.WriteFile(target, []byte("# T"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "link.md")); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "deep.md"), []byte("# D"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(root, "linkdir")); err != nil {
		t.Fatal(err)
	}

	notes, err := Walk(root)
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	var paths []string
	for _, n := range notes {
		paths = append(paths, n.Path)
	}
	want := []string{"a.md", "b.md", "sub/UPPER.MD", "sub/nested.md"}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths = %q, want %q", paths, want)
	}

	nested := notes[3]
	if nested.Title != "N" || !reflect.DeepEqual(nested.Frontmatter.Tags, []string{"x"}) || nested.Frontmatter.BodyStart != 3 {
		t.Errorf("nested = %+v", nested)
	}
	if !strings.Contains(string(nested.Content), "---") {
		t.Error("Content should keep frontmatter")
	}
	info, err := os.Lstat(filepath.Join(root, "a.md"))
	if err != nil {
		t.Fatal(err)
	}
	dt := notes[1].ModTime.Sub(info.ModTime())
	if dt > time.Second || dt < -time.Second {
		t.Errorf("ModTime = %v, want about %v", notes[1].ModTime, info.ModTime())
	}
}

func TestWalkDotRootAllowed(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, ".vault")
	writeFile(t, root, "inside.md", "# I")
	writeFile(t, root, ".deep/skip.md", "# s")
	notes, err := Walk(root)
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	if len(notes) != 1 || notes[0].Path != "inside.md" {
		t.Fatalf("notes = %+v", notes)
	}
}

func TestWalkNonexistentRoot(t *testing.T) {
	if _, err := Walk(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("expected error for nonexistent root")
	}
}

func TestWalkReadError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root; permissions not enforced")
	}
	root := t.TempDir()
	locked := filepath.Join(root, "locked.md")
	if err := os.WriteFile(locked, []byte("# x"), 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(locked, 0o644)
	_, err := Walk(root)
	if err == nil {
		t.Fatal("expected read error for unreadable file")
	}
	if !strings.Contains(err.Error(), "read ") {
		t.Errorf("error should mention read: %v", err)
	}
}
