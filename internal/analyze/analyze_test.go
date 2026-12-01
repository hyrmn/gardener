package analyze

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"gardener/internal/scan"
	"gardener/internal/vault"
)

var base = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func note(path string, mod time.Time, fmTags []string, inlineTags []string, links ...scan.Link) (vault.Note, scan.Result) {
	n := vault.Note{Path: path, ModTime: mod, Frontmatter: vault.Frontmatter{Tags: fmTags}}
	r := scan.Result{Links: links, Tags: inlineTags}
	return n, r
}

func TestAnalyzeLinks(t *testing.T) {
	tests := []struct {
		name string
		ns   []vault.Note
		rs   []scan.Result
		want []DeadEnd
	}{
		{
			name: "self-link excluded entirely",
			ns:   []vault.Note{{Path: "a.md", ModTime: base}},
			rs: []scan.Result{{Links: []scan.Link{
				{Raw: "a", Target: "a", Kind: scan.LinkWiki, Line: 1},
			}}},
			want: []DeadEnd{},
		},
		{
			name: "dead wikilink",
			ns:   []vault.Note{{Path: "a.md", ModTime: base}},
			rs: []scan.Result{{Links: []scan.Link{
				{Raw: "nope", Target: "nope", Kind: scan.LinkWiki, Line: 3},
			}}},
			want: []DeadEnd{{File: "a.md", Line: 3, Target: "nope"}},
		},
		{
			name: "dead md link from subdirectory",
			ns:   []vault.Note{{Path: "sub/n.md", ModTime: base}},
			rs: []scan.Result{{Links: []scan.Link{
				{Raw: "../missing.md", Target: "../missing.md", Kind: scan.LinkMD, Line: 7},
			}}},
			want: []DeadEnd{{File: "sub/n.md", Line: 7, Target: "../missing.md"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := analyze(tt.ns, tt.rs, Options{StaleMonths: 6, Now: base})
			if !reflect.DeepEqual(got.DeadEnds, tt.want) {
				t.Errorf("DeadEnds = %+v, want %+v", got.DeadEnds, tt.want)
			}
			if tt.want != nil && len(tt.want) > 0 && got.Summary.Links != 1 {
				t.Errorf("Summary.Links = %d, want 1", got.Summary.Links)
			}
			if tt.want != nil && len(tt.want) == 0 && got.Summary.Links != 0 {
				t.Errorf("Summary.Links = %d, want 0 (self-link excluded)", got.Summary.Links)
			}
		})
	}
}

func TestAnalyzeResolution(t *testing.T) {
	alpha, ar := note("alpha.md", base, nil, nil)
	nested, nr := note("sub/nested.md", base, nil, nil)
	nr.Links = []scan.Link{
		{Raw: "../alpha.md", Target: "../alpha.md", Kind: scan.LinkMD, Line: 1},
		{Raw: "/alpha.md", Target: "/alpha.md", Kind: scan.LinkMD, Line: 2},
		{Raw: "Alpha", Target: "Alpha", Kind: scan.LinkWiki, Line: 3},
	}

	tests := []struct {
		name string
		link scan.Link
		want int // alpha's inbound count
	}{
		{name: "md link relative from subdirectory", link: nr.Links[0], want: 1},
		{name: "md link root-relative", link: nr.Links[1], want: 1},
		{name: "wikilink stem matches filename", link: nr.Links[2], want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := analyze([]vault.Note{alpha, nested}, []scan.Result{ar, {Links: []scan.Link{tt.link}}},
				Options{StaleMonths: 6, Now: base})
			if got := r.Stubs[0].Inbound; got != tt.want {
				t.Errorf("alpha inbound = %d, want %d; deadEnds %+v", got, tt.want, r.DeadEnds)
			}
			if len(r.DeadEnds) != 0 {
				t.Errorf("DeadEnds = %+v, want none", r.DeadEnds)
			}
		})
	}
}

func TestAnalyzeCaseInsensitiveAndEmbeds(t *testing.T) {
	a, _ := note("Alpha.md", base, nil, nil)
	b, br := note("beta.md", base, nil, nil)
	br.Links = []scan.Link{
		{Raw: "ALPHA", Target: "ALPHA", Kind: scan.LinkWiki, Line: 1},
		{Raw: "![[alpha]]", Target: "alpha", Kind: scan.LinkEmbed, Line: 2},
	}
	r := analyze([]vault.Note{a, b}, []scan.Result{{}, br}, Options{StaleMonths: 6, Now: base})
	if len(r.DeadEnds) != 0 {
		t.Fatalf("DeadEnds = %+v, want none", r.DeadEnds)
	}
	if got := r.Stubs[0].Inbound; got != 1 {
		t.Errorf("Alpha.md inbound = %d, want 1 (both links resolve to it; inbound counts distinct sources)", got)
	}
	if r.Summary.Links != 2 {
		t.Errorf("Summary.Links = %d, want 2", r.Summary.Links)
	}
}

func TestAnalyzeInboundDistinctSources(t *testing.T) {
	a, _ := note("a.md", base, nil, nil)
	b, br := note("b.md", base, nil, nil)
	br.Links = []scan.Link{
		{Raw: "a", Target: "a", Kind: scan.LinkWiki, Line: 1},
		{Raw: "a", Target: "a", Kind: scan.LinkWiki, Line: 2},
		{Raw: "a", Target: "a", Kind: scan.LinkWiki, Line: 3},
		{Raw: "a", Target: "a", Kind: scan.LinkWiki, Line: 4},
	}
	r := analyze([]vault.Note{a, b}, []scan.Result{{}, br}, Options{StaleMonths: 6, Now: base})
	if got := r.Stubs[0].Inbound; got != 1 {
		t.Errorf("a.md inbound = %d, want 1 (distinct sources)", got)
	}
	if r.Summary.Links != 4 {
		t.Errorf("Summary.Links = %d, want 4", r.Summary.Links)
	}
}

func TestAnalyzeOrphans(t *testing.T) {
	a, _ := note("a.md", base, nil, nil)
	b, _ := note("b.md", base, nil, nil)
	c, _ := note("c.md", base, nil, nil)
	bc, bcr := note("bc.md", base, nil, nil)
	bcr.Links = []scan.Link{
		{Raw: "b", Target: "b", Kind: scan.LinkWiki, Line: 1},
		{Raw: "c", Target: "c", Kind: scan.LinkWiki, Line: 2},
	}
	r := analyze([]vault.Note{a, b, c, bc}, []scan.Result{{}, {}, {}, bcr},
		Options{StaleMonths: 6, Now: base})
	if want := []string{"a.md", "bc.md"}; !reflect.DeepEqual(r.Orphans, want) {
		t.Errorf("Orphans = %v, want %v", r.Orphans, want)
	}
}

func TestAnalyzeStubsOrdering(t *testing.T) {
	ns := []vault.Note{{Path: "z.md", ModTime: base}, {Path: "a.md", ModTime: base}, {Path: "m.md", ModTime: base}}
	l := scan.Link{Raw: "z", Target: "z", Kind: scan.LinkWiki, Line: 1}
	l2 := scan.Link{Raw: "m", Target: "m", Kind: scan.LinkWiki, Line: 2}
	rs := []scan.Result{{}, {Links: []scan.Link{l, l2}}, {}}
	r := analyze(ns, rs, Options{StaleMonths: 6, Now: base})
	want := []Ranked{{Path: "m.md", Inbound: 1}, {Path: "z.md", Inbound: 1}}
	if !reflect.DeepEqual(r.Stubs, want) {
		t.Errorf("Stubs = %+v, want %+v (inbound desc, then path asc)", r.Stubs, want)
	}
}

func TestAnalyzeStaleCutoff(t *testing.T) {
	tests := []struct {
		name  string
		mod   time.Time
		stale bool
	}{
		{name: "exactly at cutoff is not stale", mod: base.AddDate(0, -6, 0), stale: false},
		{name: "one second before cutoff is stale", mod: base.AddDate(0, -6, 0).Add(-time.Second), stale: true},
		{name: "recent is not stale", mod: base, stale: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n, r := note("a.md", tt.mod, nil, nil)
			got := analyze([]vault.Note{n}, []scan.Result{r}, Options{StaleMonths: 6, Now: base})
			if (len(got.Stale) == 1) != tt.stale {
				t.Errorf("Stale = %+v, want stale=%v", got.Stale, tt.stale)
			}
			if tt.stale && !got.Stale[0].ModTime.Equal(tt.mod) {
				t.Errorf("Stale ModTime = %v, want %v", got.Stale[0].ModTime, tt.mod)
			}
		})
	}
}

func TestAnalyzeTopCapping(t *testing.T) {
	now := base
	ns := []vault.Note{
		{Path: "a.md", ModTime: now},
		{Path: "b.md", ModTime: now.AddDate(0, -12, 0)},
		{Path: "c.md", ModTime: now.AddDate(0, -12, 0)},
		{Path: "d.md", ModTime: now.AddDate(0, -12, 0)},
	}
	links := scan.Result{Links: []scan.Link{{Raw: "b", Target: "b", Kind: scan.LinkWiki, Line: 1}}}
	rs := []scan.Result{links, {}, {}, {}}
	r := analyze(ns, rs, Options{StaleMonths: 6, Now: now, Top: 1})
	if len(r.Stubs) != 1 || len(r.Stale) != 1 {
		t.Errorf("Stubs = %+v, Stale = %+v; want each capped to 1", r.Stubs, r.Stale)
	}
	links.Links = append(links.Links,
		scan.Link{Raw: "c", Target: "c", Kind: scan.LinkWiki, Line: 2},
		scan.Link{Raw: "d", Target: "d", Kind: scan.LinkWiki, Line: 3},
		scan.Link{Raw: "x", Target: "x", Kind: scan.LinkWiki, Line: 4},
	)
	rs = []scan.Result{links, {}, {}, {}}
	r = analyze(ns, rs, Options{StaleMonths: 6, Now: now, Top: 1})
	if len(r.Orphans) != 1 || len(r.DeadEnds) != 1 {
		t.Errorf("Orphans = %v, DeadEnds = %+v; want uncapped", r.Orphans, r.DeadEnds)
	}
	if len(r.Stubs) != 1 || len(r.Stale) != 1 {
		t.Errorf("capped lists changed: Stubs = %+v, Stale = %+v", r.Stubs, r.Stale)
	}
}

func TestAnalyzeTopUnlimited(t *testing.T) {
	ns := []vault.Note{
		{Path: "a.md", ModTime: base.AddDate(0, -12, 0)},
		{Path: "b.md", ModTime: base.AddDate(0, -12, 0)},
		{Path: "c.md", ModTime: base.AddDate(0, -12, 0)},
	}
	r := analyze(ns, []scan.Result{{}, {}, {}}, Options{StaleMonths: 6, Now: base, Top: 0})
	if len(r.Stubs) != 3 || len(r.Stale) != 3 {
		t.Errorf("Top=0: Stubs = %d, Stale = %d, want 3 each", len(r.Stubs), len(r.Stale))
	}
	r = analyze(ns, []scan.Result{{}, {}, {}}, Options{StaleMonths: 6, Now: base, Top: -1})
	if len(r.Stubs) != 3 || len(r.Stale) != 3 {
		t.Errorf("Top=-1: Stubs = %d, Stale = %d, want 3 each", len(r.Stubs), len(r.Stale))
	}
}

func TestAnalyzeTags(t *testing.T) {
	tests := []struct {
		name      string
		fmTags    []string
		inline    []string
		otherFm   []string
		singleton []string
		totalTags int
	}{
		{
			name:      "frontmatter and inline union with lowercasing",
			fmTags:    []string{"Shared", "Hub "},
			inline:    []string{"shared"},
			singleton: []string{"hub", "shared"},
			totalTags: 2,
		},
		{
			name:      "multi-note tags are not singletons",
			fmTags:    []string{"Shared"},
			otherFm:   []string{"shared"},
			singleton: []string{},
			totalTags: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n1, r1 := note("a.md", base, tt.fmTags, tt.inline)
			n2, r2 := note("b.md", base, tt.otherFm, nil)
			got := analyze([]vault.Note{n1, n2}, []scan.Result{r1, r2},
				Options{StaleMonths: 6, Now: base})
			if !reflect.DeepEqual(got.SingletonTags, tt.singleton) {
				t.Errorf("SingletonTags = %v, want %v", got.SingletonTags, tt.singleton)
			}
			if got.Summary.Tags != tt.totalTags {
				t.Errorf("Summary.Tags = %d, want %d", got.Summary.Tags, tt.totalTags)
			}
		})
	}
}

func TestAnalyzeDeadEndsSameLineOrder(t *testing.T) {
	n, r := note("a.md", base, nil, nil)
	r.Links = []scan.Link{
		{Raw: "missing-a", Target: "missing-a", Kind: scan.LinkWiki, Line: 2},
		{Raw: "missing-b", Target: "missing-b", Kind: scan.LinkWiki, Line: 2},
	}
	got := analyze([]vault.Note{n}, []scan.Result{r}, Options{StaleMonths: 6, Now: base})
	want := []DeadEnd{
		{File: "a.md", Line: 2, Target: "missing-a"},
		{File: "a.md", Line: 2, Target: "missing-b"},
	}
	if !reflect.DeepEqual(got.DeadEnds, want) {
		t.Errorf("DeadEnds = %+v, want %+v (left-to-right order on same line)", got.DeadEnds, want)
	}
}

func TestAnalyzeWorkedExample(t *testing.T) {
	alpha, ar := note("alpha.md", base, []string{"shared", "hub"}, nil)
	ar.Links = []scan.Link{
		{Raw: "beta", Target: "beta", Kind: scan.LinkWiki, Line: 1},
		{Raw: "GAMMA", Target: "GAMMA", Kind: scan.LinkWiki, Line: 2},
		{Raw: "does-not-exist", Target: "does-not-exist", Kind: scan.LinkWiki, Line: 3},
		{Raw: "![[delta]]", Target: "delta", Kind: scan.LinkEmbed, Line: 4},
		{Raw: "alpha", Target: "alpha", Kind: scan.LinkWiki, Line: 5},
	}
	beta, br := note("beta.md", base, nil, nil)
	br.Links = []scan.Link{{Raw: "Alpha|the hub", Target: "Alpha", Kind: scan.LinkWiki, Line: 1}}
	gamma, gr := note("gamma.md", base, nil, []string{"shared"})
	gr.Links = []scan.Link{{Raw: "alpha", Target: "alpha", Kind: scan.LinkWiki, Line: 1}}
	delta, dr := note("delta.md", base, nil, nil)

	r := analyze([]vault.Note{alpha, beta, gamma, delta}, []scan.Result{ar, br, gr, dr},
		Options{StaleMonths: 6, Now: base})

	wantDead := []DeadEnd{{File: "alpha.md", Line: 3, Target: "does-not-exist"}}
	if !reflect.DeepEqual(r.DeadEnds, wantDead) {
		t.Errorf("DeadEnds = %+v, want %+v", r.DeadEnds, wantDead)
	}
	if len(r.Orphans) != 0 {
		t.Errorf("Orphans = %v, want empty", r.Orphans)
	}
	if got := r.Stubs[0]; got.Path != "delta.md" {
		t.Errorf("stubs = %+v, want delta.md only (zero outbound)", r.Stubs)
	} else if got.Inbound != 1 {
		t.Errorf("delta inbound = %d, want 1", got.Inbound)
	}
	if !reflect.DeepEqual(r.SingletonTags, []string{"hub"}) {
		t.Errorf("SingletonTags = %v, want [hub]", r.SingletonTags)
	}
	if r.Summary.Tags != 2 {
		t.Errorf("Summary.Tags = %d, want 2 (shared, hub)", r.Summary.Tags)
	}
	if r.Summary.Links != 6 {
		t.Errorf("Summary.Links = %d, want 6 (5 alive + 1 dead, self excluded)", r.Summary.Links)
	}
	if r.Summary.Notes != 4 {
		t.Errorf("Summary.Notes = %d, want 4", r.Summary.Notes)
	}
}

func TestAnalyzeEmptyVault(t *testing.T) {
	r := analyze(nil, nil, Options{StaleMonths: 6, Now: base})
	if r.Orphans == nil || r.Stubs == nil || r.DeadEnds == nil || r.Stale == nil || r.SingletonTags == nil {
		t.Fatalf("slices must be non-nil: %+v", r)
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{`"orphans":[]`, `"stubs":[]`, `"deadEnds":[]`, `"stale":[]`, `"singletonTags":[]`} {
		if !strings.Contains(string(b), s) {
			t.Errorf("JSON %s missing %q", b, s)
		}
	}
}
