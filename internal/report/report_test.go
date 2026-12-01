package report

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"gardener/internal/analyze"
)

var mod = time.Date(2024, 3, 15, 10, 0, 0, 0, time.UTC)

func fullReport() analyze.Report {
	return analyze.Report{
		Summary: analyze.Summary{Notes: 3, Links: 7, Tags: 2},
		Orphans: []string{"orphan/note.md"},
		Stubs: []analyze.Ranked{
			{Path: "stub.md", Inbound: 1},
			{Path: "another-stub.md", Inbound: 5},
		},
		DeadEnds: []analyze.DeadEnd{{File: "a.md", Line: 12, Target: "missing-note"}},
		Stale: []analyze.Ranked{
			{Path: "old.md", Inbound: 2, ModTime: mod},
		},
		SingletonTags: []string{"gardening"},
	}
}

func TestMarkdown(t *testing.T) {
	tests := []struct {
		name string
		r    analyze.Report
		want []string
		notW []string
	}{
		{
			name: "full report",
			r:    fullReport(),
			want: []string{
				"# Garden Health\n",
				"## Summary", "## Orphaned notes", "## Dead ends", "## Stubs", "## Stale notes", "## Singleton tags",
				"- Notes: 3", "- Links: 7", "- Tags: 2",
				"- orphan/note.md",
				"- a.md:12 links to missing note missing-note",
				"- stub.md — 1 inbound", "- another-stub.md — 5 inbound",
				"- old.md — 2 inbound — last modified 2024-03-15",
				"- gardening",
			},
		},
		{
			name: "empty report",
			r: analyze.Report{
				Summary:       analyze.Summary{},
				Orphans:       []string{},
				Stubs:         []analyze.Ranked{},
				DeadEnds:      []analyze.DeadEnd{},
				Stale:         []analyze.Ranked{},
				SingletonTags: []string{},
			},
			want: []string{
				"## Summary", "## Orphaned notes", "## Dead ends", "## Stubs", "## Stale notes", "## Singleton tags",
				"- Notes: 0", "- Links: 0", "- Tags: 0",
				"None.",
			},
			notW: []string{"- []"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Markdown(tt.r)
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("Markdown missing %q:\n%s", w, got)
				}
			}
			for _, w := range tt.notW {
				if strings.Contains(got, w) {
					t.Errorf("Markdown unexpectedly contains %q", w)
				}
			}
			if !strings.HasSuffix(got, "\n") {
				t.Errorf("Markdown must end with newline")
			}
		})
	}
}

func TestMarkdownEmptySections(t *testing.T) {
	got := Markdown(analyze.Report{})
	sections := strings.Split(got, "## ")
	none := 0
	for _, s := range sections[1:] {
		if strings.Contains(s, "None.\n") {
			none++
		}
	}
	if none != 5 {
		t.Errorf("found %d 'None.' sections, want 5:\n%s", none, got)
	}
}

func TestJSON(t *testing.T) {
	t.Run("empty report emits arrays not null", func(t *testing.T) {
		b, err := JSON(analyze.Report{})
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		for _, want := range []string{`"orphans": []`, `"stubs": []`, `"deadEnds": []`, `"stale": []`, `"singletonTags": []`} {
			if !strings.Contains(s, want) {
				t.Errorf("JSON missing %q: %s", want, s)
			}
		}
		if strings.Contains(s, "null") {
			t.Errorf("JSON contains null: %s", s)
		}
		if !strings.HasSuffix(s, "\n") {
			t.Error("JSON must end with trailing newline")
		}
	})

	t.Run("omitzero modTime", func(t *testing.T) {
		b, err := JSON(analyze.Report{Stubs: []analyze.Ranked{{Path: "s.md"}}, Stale: []analyze.Ranked{{Path: "o.md", ModTime: mod}}})
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		if strings.Contains(s, "modTime") && strings.Count(s, "modTime") != 1 {
			t.Errorf("expected exactly one modTime key: %s", s)
		}
		if !strings.Contains(s, `"modTime": "2024-03-15T10:00:00Z"`) {
			t.Errorf("stale entry missing modTime: %s", s)
		}
		stubSection := s[strings.Index(s, `"path": "s.md"`):]
		endStub := strings.Index(stubSection, "}")
		if strings.Contains(stubSection[:endStub], "modTime") {
			t.Errorf("stub entry should omit zero modTime: %s", s)
		}
	})

	t.Run("round-trip", func(t *testing.T) {
		want := fullReport()
		b, err := JSON(want)
		if err != nil {
			t.Fatal(err)
		}
		var got analyze.Report
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("round-trip mismatch:\ngot  %+v\nwant %+v", got, want)
		}
	})
}

func TestRender(t *testing.T) {
	md := Markdown(fullReport())

	t.Run("TTY=false writes raw markdown without ANSI", func(t *testing.T) {
		var buf bytes.Buffer
		if err := Render(md, &buf, RenderOptions{}); err != nil {
			t.Fatal(err)
		}
		if buf.String() != md {
			t.Errorf("output differs from input:\n%q\nwant\n%q", buf.String(), md)
		}
		if strings.Contains(buf.String(), "\x1b[") {
			t.Error("non-TTY output must not contain ANSI escapes")
		}
	})

	t.Run("TTY=true dark renders styled markdown", func(t *testing.T) {
		t.Setenv("GLAMOUR_STYLE", "")
		var buf bytes.Buffer
		if err := Render(md, &buf, RenderOptions{TTY: true, Dark: true}); err != nil {
			t.Fatal(err)
		}
		out := buf.String()
		if !strings.Contains(out, "\x1b[") {
			t.Errorf("TTY output should contain ANSI styling:\n%q", out)
		}
		if !strings.Contains(out, "Garden") || !strings.Contains(out, "Health") {
			t.Errorf("TTY output should still contain heading text:\n%q", out)
		}
		if !strings.Contains(out, "orphan/note.md") {
			t.Errorf("TTY output should contain raw paths:\n%q", out)
		}
	})
}
