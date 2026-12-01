// Package analyze computes garden health metrics from scanned notes.
package analyze

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gardener/internal/scan"
	"gardener/internal/vault"
)

type Options struct {
	StaleMonths int
	Top         int
	Now         time.Time
}

type Summary struct {
	Notes int `json:"notes"`
	Links int `json:"links"`
	Tags  int `json:"tags"`
}

type DeadEnd struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Target string `json:"target"`
}

type Ranked struct {
	Path    string    `json:"path"`
	Inbound int       `json:"inbound"`
	ModTime time.Time `json:"modTime,omitzero"`
}

type Report struct {
	Summary       Summary   `json:"summary"`
	Orphans       []string  `json:"orphans"`
	Stubs         []Ranked  `json:"stubs"`
	DeadEnds      []DeadEnd `json:"deadEnds"`
	Stale         []Ranked  `json:"stale"`
	SingletonTags []string  `json:"singletonTags"`
}

// Run walks the vault at root, scans every note, and returns the health report.
func Run(root string, opts Options) (Report, error) {
	notes, err := vault.Walk(root)
	if err != nil {
		return Report{}, fmt.Errorf("analyze: walk %q: %w", root, err)
	}
	results := make([]scan.Result, len(notes))
	for i, n := range notes {
		results[i] = scan.Scan(n.Content, n.Frontmatter.BodyStart)
	}
	return analyze(notes, results, opts), nil
}

func analyze(notes []vault.Note, results []scan.Result, opts Options) Report {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}

	pathIdx := make(map[string][]int, len(notes))
	stemIdx := make(map[string][]int)
	for i, n := range notes {
		p := strings.ToLower(n.Path)
		pathIdx[p] = append(pathIdx[p], i)
		stem := strings.TrimSuffix(filepath.Base(p), ".md")
		stemIdx[stem] = append(stemIdx[stem], i)
	}

	inbound := make([]map[int]bool, len(notes))
	outbound := make([]int, len(notes))
	for i := range inbound {
		inbound[i] = make(map[int]bool)
	}

	tagCount := make(map[string]int)
	for i, n := range notes {
		seen := make(map[string]bool)
		for _, t := range n.Frontmatter.Tags {
			addTag(tagCount, seen, t)
		}
		for _, t := range results[i].Tags {
			addTag(tagCount, seen, t)
		}
	}

	deadEnds := make([]DeadEnd, 0)
	links := 0
	for i := range notes {
		ls := results[i].Links
		sort.SliceStable(ls, func(a, b int) bool { return ls[a].Line < ls[b].Line })
		for _, l := range ls {
			var targets []int
			switch l.Kind {
			case scan.LinkWiki, scan.LinkEmbed:
				targets = stemIdx[strings.ToLower(l.Target)]
			case scan.LinkMD:
				p := l.Target
				p = strings.TrimPrefix(p, "/")
				if !strings.HasPrefix(l.Target, "/") {
					p = filepath.ToSlash(filepath.Clean(filepath.Join(filepath.Dir(notes[i].Path), p)))
				}
				targets = pathIdx[strings.ToLower(p)]
			}
			others := make([]int, 0, len(targets))
			for _, t := range targets {
				if t != i {
					others = append(others, t)
				}
			}
			if len(others) > 0 {
				links++
				outbound[i]++
				for _, t := range others {
					inbound[t][i] = true
				}
			} else if len(targets) == 0 {
				links++
				deadEnds = append(deadEnds, DeadEnd{File: notes[i].Path, Line: l.Line, Target: l.Raw})
			}
		}
	}

	orphans := make([]string, 0)
	for i, n := range notes {
		if len(inbound[i]) == 0 {
			orphans = append(orphans, n.Path)
		}
	}
	sort.Strings(orphans)

	stubs := make([]Ranked, 0)
	for i, n := range notes {
		if outbound[i] == 0 {
			stubs = append(stubs, Ranked{Path: n.Path, Inbound: len(inbound[i])})
		}
	}

	stale := make([]Ranked, 0)
	cutoff := now.AddDate(0, -opts.StaleMonths, 0)
	for i, n := range notes {
		if n.ModTime.Before(cutoff) {
			stale = append(stale, Ranked{Path: n.Path, Inbound: len(inbound[i]), ModTime: n.ModTime})
		}
	}

	sortRanked(stubs)
	sortRanked(stale)
	stubs = capRanked(stubs, opts.Top)
	stale = capRanked(stale, opts.Top)

	singletonTags := make([]string, 0)
	for t, c := range tagCount {
		if c == 1 {
			singletonTags = append(singletonTags, t)
		}
	}
	sort.Strings(singletonTags)

	sort.SliceStable(deadEnds, func(a, b int) bool {
		if deadEnds[a].File != deadEnds[b].File {
			return deadEnds[a].File < deadEnds[b].File
		}
		return deadEnds[a].Line < deadEnds[b].Line
	})

	return Report{
		Summary:       Summary{Notes: len(notes), Links: links, Tags: len(tagCount)},
		Orphans:       orphans,
		Stubs:         stubs,
		DeadEnds:      deadEnds,
		Stale:         stale,
		SingletonTags: singletonTags,
	}
}

func addTag(tagCount map[string]int, seen map[string]bool, t string) {
	t = strings.ToLower(strings.TrimSpace(t))
	if t == "" || seen[t] {
		return
	}
	seen[t] = true
	tagCount[t]++
}

func sortRanked(rs []Ranked) {
	sort.Slice(rs, func(a, b int) bool {
		if rs[a].Inbound != rs[b].Inbound {
			return rs[a].Inbound > rs[b].Inbound
		}
		return rs[a].Path < rs[b].Path
	})
}

func capRanked(rs []Ranked, top int) []Ranked {
	if top <= 0 || len(rs) <= top {
		return rs
	}
	return rs[:top]
}
