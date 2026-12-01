// Package report renders garden health reports as Markdown, JSON, or terminal output.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/styles"

	"gardener/internal/analyze"
)

// Markdown renders the report as plain Markdown text.
func Markdown(r analyze.Report) string {
	var b strings.Builder
	b.WriteString("# Garden Health\n\n")

	b.WriteString("## Summary\n\n")
	fmt.Fprintf(&b, "- Notes: %d\n", r.Summary.Notes)
	fmt.Fprintf(&b, "- Links: %d\n", r.Summary.Links)
	fmt.Fprintf(&b, "- Tags: %d\n\n", r.Summary.Tags)

	b.WriteString("## Orphaned notes\n\n")
	if len(r.Orphans) == 0 {
		b.WriteString("None.\n\n")
	} else {
		for _, p := range r.Orphans {
			fmt.Fprintf(&b, "- %s\n", p)
		}
		b.WriteString("\n")
	}

	b.WriteString("## Dead ends\n\n")
	if len(r.DeadEnds) == 0 {
		b.WriteString("None.\n\n")
	} else {
		for _, d := range r.DeadEnds {
			fmt.Fprintf(&b, "- %s:%d links to missing note %s\n", d.File, d.Line, d.Target)
		}
		b.WriteString("\n")
	}

	b.WriteString("## Stubs\n\n")
	if len(r.Stubs) == 0 {
		b.WriteString("None.\n\n")
	} else {
		for _, s := range r.Stubs {
			fmt.Fprintf(&b, "- %s — %d inbound\n", s.Path, s.Inbound)
		}
		b.WriteString("\n")
	}

	b.WriteString("## Stale notes\n\n")
	if len(r.Stale) == 0 {
		b.WriteString("None.\n\n")
	} else {
		for _, s := range r.Stale {
			fmt.Fprintf(&b, "- %s — %d inbound — last modified %s\n", s.Path, s.Inbound, s.ModTime.Format("2006-01-02"))
		}
		b.WriteString("\n")
	}

	b.WriteString("## Singleton tags\n\n")
	if len(r.SingletonTags) == 0 {
		b.WriteString("None.\n")
	} else {
		for _, t := range r.SingletonTags {
			fmt.Fprintf(&b, "- %s\n", t)
		}
	}

	return b.String()
}

// JSON renders the report as indented JSON with a trailing newline.
// Nil slices are emitted as [] so output never contains null.
func JSON(r analyze.Report) ([]byte, error) {
	if r.Orphans == nil {
		r.Orphans = []string{}
	}
	if r.Stubs == nil {
		r.Stubs = []analyze.Ranked{}
	}
	if r.DeadEnds == nil {
		r.DeadEnds = []analyze.DeadEnd{}
	}
	if r.Stale == nil {
		r.Stale = []analyze.Ranked{}
	}
	if r.SingletonTags == nil {
		r.SingletonTags = []string{}
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

type RenderOptions struct {
	TTY   bool
	Width int
	Dark  bool
}

// Render writes md to w raw, or styled for a terminal when opts.TTY is set.
func Render(md string, w io.Writer, opts RenderOptions) error {
	if !opts.TTY {
		_, err := io.WriteString(w, md)
		return err
	}
	style := os.Getenv("GLAMOUR_STYLE")
	if style == "" {
		if opts.Dark {
			style = styles.DarkStyle
		} else {
			style = styles.LightStyle
		}
	}
	width := opts.Width
	if width <= 0 {
		width = 80
	}
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStylePath(style),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		return fmt.Errorf("report: new renderer: %w", err)
	}
	out, err := renderer.Render(md)
	if err != nil {
		return fmt.Errorf("report: render: %w", err)
	}
	_, err = io.WriteString(w, out)
	return err
}
