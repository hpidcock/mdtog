package gdoc

import (
	"strconv"
	"strings"
)

// mdtogState holds the active mdtog processing state during a document walk.
type mdtogState struct {
	active bool // whether content is currently being emitted
	hs     int  // heading shift: output level = clamp(1..6, markdown_level + hs)
}

// mdtogDirective is the parsed form of a <!-- mdtog ... --> comment.
type mdtogDirective struct {
	begin bool
	end   bool
	vars  map[string]string
}

// parseMdtogComment tries to parse a raw HTML comment string as an mdtog
// directive. raw may include or omit the <!-- --> markers. Returns
// (directive, true) when the comment is an mdtog directive.
func parseMdtogComment(raw string) (mdtogDirective, bool) {
	s := strings.TrimSpace(raw)
	// Strip <!-- ... --> markers if present.
	if strings.HasPrefix(s, "<!--") {
		s = strings.TrimPrefix(s, "<!--")
		if idx := strings.Index(s, "-->"); idx >= 0 {
			s = s[:idx]
		}
	}
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(strings.ToLower(s), "mdtog") {
		return mdtogDirective{}, false
	}
	rest := strings.TrimSpace(s[len("mdtog"):])

	d := mdtogDirective{vars: make(map[string]string)}
	parts := strings.Fields(rest)
	i := 0
	if len(parts) > 0 {
		switch strings.ToLower(parts[0]) {
		case "begin":
			d.begin = true
			i = 1
		case "end":
			d.end = true
			i = 1
		}
	}
	for ; i < len(parts); i++ {
		if eq := strings.IndexByte(parts[i], '='); eq > 0 {
			key := strings.ToLower(parts[i][:eq])
			val := parts[i][eq+1:]
			d.vars[key] = val
		}
	}
	return d, true
}

// apply updates the state based on a parsed directive.
func (s *mdtogState) apply(d mdtogDirective) {
	if d.begin {
		s.active = true
	} else if d.end {
		s.active = false
	}
	if v, ok := d.vars["hs"]; ok {
		if n, err := strconv.Atoi(v); err == nil {
			s.hs = n
		}
	}
}

// shiftHeading applies the heading shift, clamping to [1, 6].
func (s *mdtogState) shiftHeading(level int) int {
	out := level + s.hs
	if out < 1 {
		return 1
	}
	if out > 6 {
		return 6
	}
	return out
}

// hasMdtogSections reports whether the markdown contains any
// <!-- mdtog begin ... --> or <!-- mdtog end ... --> directives, which means
// the document uses explicit section markers and content outside them should
// be suppressed by default.
func hasMdtogSections(md []byte) bool {
	lower := strings.ToLower(string(md))
	return strings.Contains(lower, "<!-- mdtog begin") ||
		strings.Contains(lower, "<!-- mdtog end")
}
