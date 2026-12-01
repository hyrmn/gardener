// Package scan extracts links and tags from Markdown note content.
package scan

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Kind uint8

const (
	LinkWiki Kind = iota
	LinkEmbed
	LinkMD
)

type Link struct {
	Raw    string
	Target string
	Kind   Kind
	Line   int
}

type Result struct {
	Links []Link
	Tags  []string
}

var (
	mdLinkRe = regexp.MustCompile(`\[([^\[\]]*)\]\(([^)]*)\)`)
	schemeRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)
)

// Scan extracts wikilinks, embeds, .md markdown links, and inline tags from
// the body lines (line index >= bodyStart) of LF-normalized content.
func Scan(content []byte, bodyStart int) Result {
	var res Result
	seen := map[string]bool{}
	inFence := false
	var fenceChar byte
	fenceLen := 0
	lines := strings.Split(string(content), "\n")
	for i := bodyStart; i < len(lines); i++ {
		line := lines[i]
		if c, n := fenceRun(line); c != 0 {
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
		masks := lineMasks(line)
		var ls []lineLink
		ls = append(ls, wikiLinks(line, masks, i+1)...)
		ls = append(ls, mdLinks(line, masks, i+1)...)
		sort.SliceStable(ls, func(a, b int) bool { return ls[a].pos < ls[b].pos })
		for _, l := range ls {
			res.Links = append(res.Links, l.link)
		}
		for _, tag := range lineTags(line, masks) {
			if !seen[tag] {
				seen[tag] = true
				res.Tags = append(res.Tags, tag)
			}
		}
	}
	return res
}

type lineLink struct {
	pos  int
	link Link
}

type span struct{ start, end int }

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

// lineMasks computes byte ranges to ignore: inline code spans and %%comments%%.
func lineMasks(line string) []span {
	var spans []span
	i := 0
	for i < len(line) {
		if line[i] != '`' {
			i++
			continue
		}
		n := runLen(line, i, '`')
		j, closed := i+n, false
		for j < len(line) {
			if line[j] == '`' {
				m := runLen(line, j, '`')
				if m == n {
					closed = true
					break
				}
				j += m
				continue
			}
			j++
		}
		if closed {
			spans = append(spans, span{i, j + n})
			i = j + n
		} else {
			spans = append(spans, span{i, i + n})
			i += n
		}
	}
	off := 0
	for off < len(line) {
		k := strings.Index(line[off:], "%%")
		if k < 0 {
			break
		}
		start := off + k
		if masked(spans, start) {
			off = start + 2
			continue
		}
		end := -1
		for j := start + 2; j < len(line); {
			l := strings.Index(line[j:], "%%")
			if l < 0 {
				break
			}
			if masked(spans, j+l) {
				j += l + 2
				continue
			}
			end = j + l + 2
			break
		}
		if end >= 0 {
			spans = append(spans, span{start, end})
			off = end
		} else {
			spans = append(spans, span{start, len(line)})
			off = len(line)
		}
	}
	return spans
}

func runLen(s string, i int, c byte) int {
	n := 0
	for i+n < len(s) && s[i+n] == c {
		n++
	}
	return n
}

func masked(spans []span, pos int) bool {
	for _, sp := range spans {
		if pos >= sp.start && pos < sp.end {
			return true
		}
	}
	return false
}

func spanUnmasked(spans []span, start, end int) bool {
	for p := start; p < end; p++ {
		if masked(spans, p) {
			return false
		}
	}
	return true
}

func wikiLinks(line string, masks []span, lineNo int) []lineLink {
	var out []lineLink
	p := 0
	for {
		k := strings.Index(line[p:], "[[")
		if k < 0 {
			return out
		}
		start := p + k
		p = start + 2
		if masked(masks, start) {
			continue
		}
		e := strings.Index(line[p:], "]]")
		if e < 0 {
			continue
		}
		inner := line[p : p+e]
		p = p + e + 2
		kind := LinkWiki
		if start > 0 && line[start-1] == '!' && !masked(masks, start-1) {
			kind = LinkEmbed
		}
		if k := strings.Index(inner, "|"); k >= 0 {
			inner = inner[:k]
		}
		raw := strings.TrimSpace(inner)
		target := raw
		if k := strings.IndexAny(target, "#^"); k >= 0 {
			target = strings.TrimSpace(target[:k])
		}
		if target == "" {
			continue
		}
		out = append(out, lineLink{pos: start, link: Link{Raw: raw, Target: target, Kind: kind, Line: lineNo}})
	}
}

func mdLinks(line string, masks []span, lineNo int) []lineLink {
	var out []lineLink
	for _, loc := range mdLinkRe.FindAllStringSubmatchIndex(line, -1) {
		if !spanUnmasked(masks, loc[0], loc[1]) {
			continue
		}
		dest := strings.TrimSpace(line[loc[4]:loc[5]])
		if strings.HasPrefix(dest, "<") {
			if k := strings.Index(dest, ">"); k >= 0 {
				dest = dest[1:k]
			} else {
				dest = strings.TrimPrefix(dest, "<")
			}
		} else if k := strings.IndexFunc(dest, unicode.IsSpace); k >= 0 {
			dest = dest[:k]
		}
		if dest == "" || strings.HasPrefix(dest, "#") || schemeRe.MatchString(dest) {
			continue
		}
		raw := dest
		if d, err := url.PathUnescape(dest); err == nil {
			raw = d
		}
		target := raw
		if k := strings.Index(target, "#"); k >= 0 {
			target = target[:k]
		}
		if !strings.HasSuffix(strings.ToLower(target), ".md") {
			continue
		}
		kind := LinkMD
		if loc[0] > 0 && line[loc[0]-1] == '!' && !masked(masks, loc[0]-1) {
			kind = LinkEmbed
		}
		out = append(out, lineLink{pos: loc[0], link: Link{Raw: raw, Target: target, Kind: kind, Line: lineNo}})
	}
	return out
}

func lineTags(line string, masks []span) []string {
	var tags []string
	for p := 0; p < len(line); p++ {
		if line[p] != '#' || masked(masks, p) {
			continue
		}
		if p > 0 {
			r, _ := utf8.DecodeLastRuneInString(line[:p])
			if !unicode.IsSpace(r) && !strings.ContainsRune("`{'\",;:", r) {
				continue
			}
		}
		n := tagBodyLen(line[p+1:])
		if n == 0 {
			continue
		}
		body := strings.ToLower(line[p+1 : p+1+n])
		if (n == 3 || n == 6) && isHex(body) {
			continue
		}
		tags = append(tags, body)
		p += n
	}
	return tags
}

func tagBodyLen(s string) int {
	if s == "" || !isASCIILetter(s[0]) {
		return 0
	}
	n := 1
	for n < len(s) && isTagBodyChar(s[n]) {
		n++
	}
	return n
}

func isTagBodyChar(c byte) bool {
	return isASCIILetter(c) || (c >= '0' && c <= '9') || c == '_' || c == '-' || c == '/'
}

func isASCIILetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}
