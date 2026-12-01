package scan

import (
	"reflect"
	"testing"
)

func TestScanLinks(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		bodyStart int
		want      []Link
		wantTags  []string
	}{
		{
			name:    "wiki with alias",
			content: "[[Alpha|the hub]]",
			want:    []Link{{Raw: "Alpha", Target: "Alpha", Kind: LinkWiki, Line: 1}},
		},
		{
			name:    "wiki with heading anchor",
			content: "[[does-not-exist#missing-heading]]",
			want:    []Link{{Raw: "does-not-exist#missing-heading", Target: "does-not-exist", Kind: LinkWiki, Line: 1}},
		},
		{
			name:    "wiki with block anchor",
			content: "[[note#^block-id]]",
			want:    []Link{{Raw: "note#^block-id", Target: "note", Kind: LinkWiki, Line: 1}},
		},
		{
			name:    "self anchor skipped",
			content: "[[#selfanchor]]",
			want:    nil,
		},
		{
			name:    "empty alias skipped",
			content: "[[|empty-alias]]",
			want:    nil,
		},
		{
			name:    "embed",
			content: "![[Alpha]]",
			want:    []Link{{Raw: "Alpha", Target: "Alpha", Kind: LinkEmbed, Line: 1}},
		},
		{
			name:    "backtick fence ignored",
			content: "```\n[[Alpha]]\n```",
			want:    nil,
		},
		{
			name:    "tilde fence with info string and longer close",
			content: "~~~md\n[[Alpha]]\n~~~~~~",
			want:    nil,
		},
		{
			name:    "different fence char does not close",
			content: "```\n[[Alpha]]\n~~~\n[[Beta]]\n```",
			want:    nil,
		},
		{
			name:    "inline code span ignored",
			content: "see `[[Alpha]]` here",
			want:    nil,
		},
		{
			name:    "unclosed inline code masks only the backticks",
			content: "a ` [[Alpha]]",
			want:    []Link{{Raw: "Alpha", Target: "Alpha", Kind: LinkWiki, Line: 1}},
		},
		{
			name:    "comment pair ignored",
			content: "%% [[Alpha]] %%",
			want:    nil,
		},
		{
			name:    "comment to end of line ignored",
			content: "%% hidden [[Alpha]]",
			want:    nil,
		},
		{
			name:     "percent pair inside code span is not a comment",
			content:  "`%%` [[real]] #tag",
			want:     []Link{{Raw: "real", Target: "real", Kind: LinkWiki, Line: 1}},
			wantTags: []string{"tag"},
		},
		{
			name:    "comment pair after code span still masks",
			content: "`x` %%[[hidden]]%%",
			want:    nil,
		},
		{
			name:    "comment mask ends at pair",
			content: "`x` %%[[masked]]%% [[real]]",
			want:    []Link{{Raw: "real", Target: "real", Kind: LinkWiki, Line: 1}},
		},
		{
			name:    "md image embed is LinkEmbed",
			content: "![alt](note.md)",
			want:    []Link{{Raw: "note.md", Target: "note.md", Kind: LinkEmbed, Line: 1}},
		},
		{
			name:    "md without bang stays LinkMD",
			content: "[t](note.md)",
			want:    []Link{{Raw: "note.md", Target: "note.md", Kind: LinkMD, Line: 1}},
		},
		{
			name:    "md basic",
			content: "[Alpha](alpha.md)",
			want:    []Link{{Raw: "alpha.md", Target: "alpha.md", Kind: LinkMD, Line: 1}},
		},
		{
			name:    "md angle brackets",
			content: "[angle](<../alpha.md>)",
			want:    []Link{{Raw: "../alpha.md", Target: "../alpha.md", Kind: LinkMD, Line: 1}},
		},
		{
			name:    "md percent-decoded",
			content: "[enc](../alpha%2Emd)",
			want:    []Link{{Raw: "../alpha.md", Target: "../alpha.md", Kind: LinkMD, Line: 1}},
		},
		{
			name:    "md invalid escape keeps raw",
			content: "[x](a%zz.md)",
			want:    []Link{{Raw: "a%zz.md", Target: "a%zz.md", Kind: LinkMD, Line: 1}},
		},
		{
			name:    "md with title",
			content: `[t](missing.md "x")`,
			want:    []Link{{Raw: "missing.md", Target: "missing.md", Kind: LinkMD, Line: 1}},
		},
		{
			name:    "md image dropped",
			content: "[t](img.png)",
			want:    nil,
		},
		{
			name:    "md scheme dropped",
			content: "[x](https://ex.com/a.md)",
			want:    nil,
		},
		{
			name:    "md windows drive dropped",
			content: "[x](C:/notes/a.md)",
			want:    nil,
		},
		{
			name:    "md anchor-only dropped",
			content: "[x](#frag)",
			want:    nil,
		},
		{
			name:    "md anchor kept in raw",
			content: "[x](a.md#frag)",
			want:    []Link{{Raw: "a.md#frag", Target: "a.md", Kind: LinkMD, Line: 1}},
		},
		{
			name:    "md block anchor",
			content: "[x](a.md#^bid)",
			want:    []Link{{Raw: "a.md#^bid", Target: "a.md", Kind: LinkMD, Line: 1}},
		},
		{
			name:    "md inside fence ignored",
			content: "```\n[a](b.md)\n```",
			want:    nil,
		},
		{
			name:    "links collected in line order",
			content: "intro\n[[A]]\nlater [B](b.md)\nafter [[C]]",
			want: []Link{
				{Raw: "A", Target: "A", Kind: LinkWiki, Line: 2},
				{Raw: "b.md", Target: "b.md", Kind: LinkMD, Line: 3},
				{Raw: "C", Target: "C", Kind: LinkWiki, Line: 4},
			},
		},
		{
			name:    "same line sorted by position",
			content: "[[A]] and [B](b.md)",
			want: []Link{
				{Raw: "A", Target: "A", Kind: LinkWiki, Line: 1},
				{Raw: "b.md", Target: "b.md", Kind: LinkMD, Line: 1},
			},
		},
		{
			name:      "lines before bodyStart never scanned",
			content:   "---\n[[nope]] #noTag\n---\n[[Yes]]",
			bodyStart: 3,
			want:      []Link{{Raw: "Yes", Target: "Yes", Kind: LinkWiki, Line: 4}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Scan([]byte(tt.content), tt.bodyStart)
			if !reflect.DeepEqual(got.Links, tt.want) {
				t.Errorf("Links = %+v, want %+v", got.Links, tt.want)
			}
			if !reflect.DeepEqual(got.Tags, tt.wantTags) {
				t.Errorf("Tags = %q, want %q", got.Tags, tt.wantTags)
			}
		})
	}
}

func TestScanTags(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		bodyStart int
		want      []string
	}{
		{name: "simple", content: "#tag", want: []string{"tag"}},
		{name: "lowercased", content: "#Tag", want: []string{"tag"}},
		{name: "hex 3 skipped", content: "#fff", want: nil},
		{name: "hex 6 skipped", content: "#ffffff", want: nil},
		{name: "hex 6 mixed skipped", content: "#abc123", want: nil},
		{name: "non-hex 3 kept", content: "#ggg", want: []string{"ggg"}},
		{name: "digit start skipped", content: "#123", want: nil},
		{name: "letter then digits kept", content: "#a1", want: []string{"a1"}},
		{name: "double hash skipped", content: "##heading", want: nil},
		{name: "heading skipped", content: "# Heading", want: nil},
		{name: "url fragment skipped", content: "https://x.com/#frag", want: nil},
		{
			name:    "preceding punctuation accepted",
			content: "{#c} \"#d\" '#e' ,#f ;#g :#h",
			want:    []string{"c", "d", "e", "f", "g", "h"},
		},
		{name: "backtick prefix accepted", content: "`#h", want: []string{"h"}},
		{name: "paren prefix skipped", content: "(#a)", want: nil},
		{name: "bracket prefix skipped", content: "[#b]", want: nil},
		{name: "wikilink anchor no tag", content: "[[#anchor]]", want: nil},
		{name: "md anchor-only no tag", content: "[x](#frag)", want: nil},
		{name: "md link fragment skipped", content: "[x](a.md#frag)", want: nil},
		{
			name:    "uniqueness order and lowercasing",
			content: "#Zed #zed #Alpha #alpha",
			want:    []string{"zed", "alpha"},
		},
		{name: "slash hyphen underscore", content: "#a/b-c_d", want: []string{"a/b-c_d"}},
		{name: "inline code masked", content: "`#tag`", want: nil},
		{name: "comment masked", content: "%% #hidden %%", want: nil},
		{name: "comment to eol masked", content: "%% #hidden", want: nil},
		{name: "fence masked", content: "```\n#tag\n```", want: nil},
		{name: "colon after tag", content: "see #note: ok", want: []string{"note"}},
		{
			name:      "frontmatter not scanned",
			content:   "---\n#fm\n---\n#real",
			bodyStart: 3,
			want:      []string{"real"},
		},
		{
			name:      "multi-line order",
			content:   "#One\n#Two\n#one",
			bodyStart: 0,
			want:      []string{"one", "two"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Scan([]byte(tt.content), tt.bodyStart)
			if !reflect.DeepEqual(got.Tags, tt.want) {
				t.Errorf("Tags = %q, want %q", got.Tags, tt.want)
			}
		})
	}
}

func TestScanLinksAndTagsTogether(t *testing.T) {
	content := "---\ntags: [seed]\n---\n# Garden\nSee [[Alpha|the hub]] and [doc](docs/guide.md#intro).\n#garden #alpha"
	res := Scan([]byte(content), 3)
	wantLinks := []Link{
		{Raw: "Alpha", Target: "Alpha", Kind: LinkWiki, Line: 5},
		{Raw: "docs/guide.md#intro", Target: "docs/guide.md", Kind: LinkMD, Line: 5},
	}
	if !reflect.DeepEqual(res.Links, wantLinks) {
		t.Errorf("Links = %+v, want %+v", res.Links, wantLinks)
	}
	wantTags := []string{"garden", "alpha"}
	if !reflect.DeepEqual(res.Tags, wantTags) {
		t.Errorf("Tags = %q, want %q", res.Tags, wantTags)
	}
}

func TestScanEmpty(t *testing.T) {
	if got := Scan(nil, 0); !reflect.DeepEqual(got, Result{}) {
		t.Errorf("Scan(nil) = %+v, want zero Result", got)
	}
}
