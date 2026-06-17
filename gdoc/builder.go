package gdoc

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// Special rune constants for GDOCS document structure.
const (
	runeTableStart = '\x10' // \uEC03 code-block start
	runeTableEnd   = '\x11'
	runeRowStart   = '\x12'
	runeCellStart  = '\x1c'
	runeCodeStart  = '\uEC03' // code block open
	runeCodeEnd    = '\uEC02' // code block close
)

// ConvertMarkdown parses markdown and returns the FF clipboard binary.
func ConvertMarkdown(md []byte) ([]byte, error) {
	b := newBuilder()
	if err := b.parseAndBuild(md); err != nil {
		return nil, err
	}
	resolved := b.buildResolved()
	gdocJSON, err := MarshalGDocJSON(resolved)
	if err != nil {
		return nil, err
	}
	return EncodeClipboard(gdocJSON)
}

// ptr returns a pointer to the given string.
func ptr(s string) *string { return &s }

// --------------------------------------------------------------------------
// ID generators
// --------------------------------------------------------------------------

func generateClipID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generating clip ID: %w", err)
	}
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func generateKixID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return "kix." + hex.EncodeToString(b)
}

func generateHeadingID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return "h." + hex.EncodeToString(b)
}

func generateTableID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return "table." + hex.EncodeToString(b)
}

// --------------------------------------------------------------------------
// Heading pre-scan
// --------------------------------------------------------------------------

// prescanHeadings scans raw markdown for heading lines, assigns a ps_hdid to
// each, and returns:
//   - a map from plain-text heading → ps_hdid (first occurrence wins)
//   - a block of reference-link definitions to prepend to the markdown
//
// The URL format ?tab=t.0#heading=<hdid> is a document-relative anchor that
// GDOCS resolves against the current document when pasted.
func prescanHeadings(md []byte) (map[string]string, []byte) {
	defs := make(map[string]string)
	var refBlock strings.Builder
	seen := make(map[string]bool) // avoid duplicate ref-link definitions

	for _, rawLine := range bytes.Split(md, []byte("\n")) {
		line := string(rawLine)
		if !strings.HasPrefix(line, "#") {
			continue
		}
		// Strip leading '#' chars to get raw heading text.
		raw := strings.TrimSpace(strings.TrimLeft(line, "#"))
		if raw == "" {
			continue
		}
		plain := stripInlineMarkdown(raw)

		// First occurrence of each plain-text key wins.
		if _, exists := defs[plain]; !exists {
			hdid := generateHeadingID()
			defs[plain] = hdid
		}
		hdid := defs[plain]
		url := "?tab=t.0#heading=" + hdid

		// Emit a reference-link definition (once per key).
		if !seen[plain] {
			seen[plain] = true
			fmt.Fprintf(&refBlock, "[%s]: %s\n", plain, url)
		}
		// Also add a definition keyed on the raw markdown text (e.g. with
		// backticks) so that [\'raw\`code\`heading\'] also resolves.
		if raw != plain && !seen[raw] {
			seen[raw] = true
			fmt.Fprintf(&refBlock, "[%s]: %s\n", raw, url)
		}
	}

	var refBytes []byte
	if refBlock.Len() > 0 {
		refBytes = []byte(refBlock.String() + "\n")
	}
	return defs, refBytes
}

// stripInlineMarkdown removes common inline markdown markers so that a heading
// like `### \`override: replace\“ yields the plain key "override: replace".
func stripInlineMarkdown(s string) string {
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	s = strings.ReplaceAll(s, "~~", "")
	s = strings.ReplaceAll(s, "`", "")
	// Remove lone * or _ used for emphasis only when at the boundaries.
	s = strings.Trim(s, "*_")
	return strings.TrimSpace(s)
}

// --------------------------------------------------------------------------
// Text style helpers
// --------------------------------------------------------------------------

// makeTextStyle builds a TextStyleJSON with sensible defaults.
// bgHex may be empty (no background) or a hex colour like "#f3f3f3".
func makeTextStyle(ff string, fs float64, bold, italic, underline, strikethrough bool, fgHex, bgHex string) *TextStyleJSON {
	var bgColor *string
	if bgHex != "" {
		bgColor = ptr(bgHex)
	}
	return &TextStyleJSON{
		Bold:          bold,
		FontSize:      fs,
		FontFamily:    ff,
		Italic:        italic,
		Strikethrough: strikethrough,
		FontWeight:    400,
		Underline:     underline,
		VerticalAlign: "nor",
		BgColor:       ColorJSON{ClrType: 0, HclrColor: bgColor},
		FgColor:       ColorJSON{ClrType: 0, HclrColor: ptr(fgHex)},
	}
}

// Pre-built styles for code blocks.
var (
	// codeTransitionStyle: empty paragraphs that bracket a code block.
	codeTransitionStyle = makeTextStyle("Ubuntu Mono", 10, false, false, false, false, "#000000", "")
	// codeBlockStartStyle: placed on the \uEC03 marker.
	codeBlockStartStyle = makeTextStyle("Ubuntu Mono", 10, false, false, false, false, "#188038", "")
	// codeBlockContentStyle: placed on the first code-content character.
	codeBlockContentStyle = makeTextStyle("Ubuntu Mono", 9, false, false, false, false, "#188038", "")
	// codeBlockEndStyle: placed on the \uEC02 marker.
	codeBlockEndStyle = makeTextStyle("Ubuntu Mono", 9, false, false, false, false, "#188038", "")
)

// --------------------------------------------------------------------------
// Inline style state
// --------------------------------------------------------------------------

type inlineState struct {
	bold          bool
	italic        bool
	underline     bool
	strikethrough bool
	code          bool
	linkURL       string
	inTableHeader bool // auto-bold for header cells
}

// textStyle converts the inline state to a TextStyleJSON.
func (s inlineState) textStyle(headingLevel int) *TextStyleJSON {
	// Per-level: font size, auto-bold, fg colour.
	// H6 and body (0) share the defaults.
	type levelStyle struct {
		fs       float64
		autoBold bool
		fg       string
	}
	body := levelStyle{fs: 11, autoBold: false, fg: "#000000"}
	levelStyles := map[int]levelStyle{
		1: {fs: 22, autoBold: true, fg: "#000000"},
		2: {fs: 22, autoBold: false, fg: "#000000"},
		3: {fs: 16, autoBold: true, fg: "#000000"},
		4: {fs: 16, autoBold: false, fg: "#000000"},
		5: {fs: 11, autoBold: true, fg: "#666666"},
	}
	lvl := body
	if ls, ok := levelStyles[headingLevel]; ok {
		lvl = ls
	}

	ff := "Ubuntu Sans"
	fs := lvl.fs
	if s.code {
		ff = "Ubuntu Mono"
		// Inline code inside a heading uses one point below the heading size.
		fs -= 1
	}

	bold := s.bold || s.inTableHeader || (lvl.autoBold && !s.code)

	fgHex := lvl.fg
	bgHex := ""
	if s.code {
		bgHex = "#f3f3f3"
	}
	return makeTextStyle(ff, fs, bold, s.italic, s.underline || s.linkURL != "", s.strikethrough, fgHex, bgHex)
}

// --------------------------------------------------------------------------
// Default list text style (used in ls_ts for every paragraph terminator).
// --------------------------------------------------------------------------

var defaultListTextStyle = makeTextStyle("Ubuntu Sans", 11, false, false, false, false, "#000000", "")

// --------------------------------------------------------------------------
// Per-character record
// --------------------------------------------------------------------------

type charRecord struct {
	r             rune
	text          *TextStyleJSON
	para          *ParaStyleJSON
	list          *ListStyleJSON
	link          *LinkStyleJSON
	docoAnchor    *DocoAnchorJSON
	bookmarkRange *BookmarkRangeJSON
	namedRange    *NamedRangeJSON
	comment       *CommentJSON
	codeSnippet   *CodeSnippetStyleJSON // non-nil only at runeCodeStart
	cell          any                   // map[string]any, non-nil at runeCellStart
	row           any                   // map[string]any, non-nil at runeRowStart
	tbl           any                   // map[string]any, non-nil at runeTableStart
}

// --------------------------------------------------------------------------
// Builder
// --------------------------------------------------------------------------

type builder struct {
	records []charRecord

	inline       inlineState
	headingLevel int

	lastText    *TextStyleJSON
	lastLinkURL string

	entityMap   map[string]any
	entityTypes map[string]string

	// Pre-scanned heading IDs: plain-text → ps_hdid.
	// First occurrence of each heading text wins, so skipped headings
	// (outside active sections) never displace the lookup for active ones.
	headingDefs map[string]string

	source []byte
}

func newBuilder() *builder {
	return &builder{
		entityMap:   make(map[string]any),
		entityTypes: make(map[string]string),
		headingDefs: make(map[string]string),
	}
}

// emitChar emits one character with the current inline state.
func (b *builder) emitChar(r rune) {
	ts := b.inline.textStyle(b.headingLevel)

	var textToEmit *TextStyleJSON
	if b.lastText == nil || !textStyleEqual(ts, b.lastText) {
		textToEmit = ts
		b.lastText = ts
	}

	var ls *LinkStyleJSON
	if b.inline.linkURL != b.lastLinkURL {
		if b.inline.linkURL != "" {
			ls = &LinkStyleJSON{Link: &LinkJSON{LinkType: 0, URL: b.inline.linkURL}}
		} else {
			ls = &LinkStyleJSON{Link: nil}
		}
		b.lastLinkURL = b.inline.linkURL
	}

	b.records = append(b.records, charRecord{r: r, text: textToEmit, link: ls})
}

// emitText emits each rune in s.
func (b *builder) emitText(s string) {
	for _, r := range s {
		b.emitChar(r)
	}
}

// normalParaStyle returns a default body-text paragraph style.
func normalParaStyle() *ParaStyleJSON {
	return &ParaStyleJSON{
		Alignment:        0,
		SectionDivider:   nil,
		HeadingLevel:     0,
		HeadingID:        "",
		FirstLineIndent:  0,
		IndentLeft:       0,
		IndentRight:      0,
		LeftToRight:      true,
		LineSpacing:      1.15,
		LineSpacingMode:  1,
		ReadingDirection: "",
		TabStops:         CVValueJSON{CV: CVOpJSON{Op: "set", OpValue: []any{}}},
	}
}

// normalListStyle returns the list-style entry for a paragraph terminator.
// nestLevel is 0-based (top = 0). Pass nil listID for non-list paragraphs.
func normalListStyle(listID *string, nestLevel int) *ListStyleJSON {
	return &ListStyleJSON{
		Nest:      nestLevel,
		ID:        listID,
		Counter:   nil,
		TextStyle: defaultListTextStyle,
	}
}

// emitNewline emits a '\n' paragraph terminator with styles.
// It resets b.lastText so the next paragraph always starts fresh.
func (b *builder) emitNewline(headingLevel int, headingID string, indentLeft float64, listID *string, listNest int) {
	ps := normalParaStyle()
	ps.HeadingLevel = headingLevel
	ps.HeadingID = headingID
	ps.IndentLeft = indentLeft

	if listID != nil {
		// listNest is 1-based internally; GDOCS uses 0-based ls_nest.
		// Indent positions match the entity's nl_(listNest-1) level:
		//   b_ifl (first-line/bullet) = 18 + 36*(listNest-1)
		//   b_il  (body text)         = 36 + 36*(listNest-1) = 36*listNest
		ps.IndentLeft = float64(36 * listNest)
		ps.FirstLineIndent = float64(18 * listNest)
	}

	if headingLevel > 0 {
		ps.KeepLinesTogether = true
		ps.KeepWithNext = true
		ps.SpaceAfter = 8
		ps.SpaceBefore = 16
		ps.SpacingMode = 1
		ps.LineSpacing = 1
		ps.BorderBetween = nullBorder
		ps.BorderBottom = nullBorder
		ps.BorderLeft = nullBorder
		ps.BorderRight = nullBorder
		ps.BorderTop = nullBorder
	}

	var linkStyle *LinkStyleJSON
	if b.lastLinkURL != "" {
		linkStyle = &LinkStyleJSON{Link: nil}
		b.lastLinkURL = ""
	}

	b.lastText = nil

	b.records = append(b.records, charRecord{
		r:    '\n',
		para: ps,
		list: normalListStyle(listID, max(0, listNest-1)),
		link: linkStyle,
	})
}

// emitCodeBlock emits a complete GDOCS code-block structure:
//
//	\uEC03  (code-block start, Ubuntu Mono 10pt green, code_snippet style)
//	… code lines (Ubuntu Mono 9pt green) …
//	\uEC02  (code-block end, Ubuntu Mono 9pt green)
//	\n  (empty para, Ubuntu Mono 10pt black)
//
// There is intentionally no leading \n; the preceding block's own
// paragraph terminator provides the single-line gap before the code block.
func (b *builder) emitCodeBlock(lines []string) {
	nls := normalListStyle(nil, 0)

	// Code block start marker.
	b.records = append(b.records, charRecord{
		r:           runeCodeStart,
		text:        codeBlockStartStyle,
		codeSnippet: &CodeSnippetStyleJSON{Level: "Unset"},
	})

	// Code content: first character of the whole block gets the content style;
	// subsequent characters (including first chars of later lines) inherit it,
	// because we do NOT reset lastText across code-block line terminators.
	firstChar := true
	for _, line := range lines {
		for _, r := range line {
			var ts *TextStyleJSON
			if firstChar {
				ts = codeBlockContentStyle
				firstChar = false
			}
			b.records = append(b.records, charRecord{r: r, text: ts})
		}
		// Line terminator: use a minimal record (no lastText reset).
		b.records = append(b.records, charRecord{
			r:    '\n',
			para: normalParaStyle(),
			list: normalListStyle(nil, 0),
		})
	}

	// Code block end marker.
	b.records = append(b.records, charRecord{
		r:    runeCodeEnd,
		text: codeBlockEndStyle,
	})

	// Transition-out: empty paragraph with Courier New 10pt black.
	b.records = append(b.records, charRecord{
		r:    '\n',
		text: codeTransitionStyle,
		para: normalParaStyle(),
		list: nls,
	})

	// Full reset for the next block.
	b.lastText = nil
	b.lastLinkURL = ""
}

// textStyleEqual checks whether two TextStyleJSON values are functionally equal.
func textStyleEqual(a, b *TextStyleJSON) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Bold == b.Bold &&
		a.FontSize == b.FontSize &&
		a.FontFamily == b.FontFamily &&
		a.Italic == b.Italic &&
		a.Strikethrough == b.Strikethrough &&
		a.Underline == b.Underline &&
		a.VerticalAlign == b.VerticalAlign &&
		a.FontWeight == b.FontWeight
}

// --------------------------------------------------------------------------
// Table style factories
// --------------------------------------------------------------------------

func newTblStyle(numCols int, tableID string) map[string]any {
	cols := make([]any, numCols)
	for i := range cols {
		cols[i] = map[string]any{
			"col_wt":  0,
			"col_wv":  250,
			"col_tf":  map[string]any{"ttf_n": "", "ttf_vn": 0},
			"col_tdt": map[string]any{"tdt_v": 0},
		}
	}
	nullCfmt := map[string]any{"cfmt_cg": nil, "cfmt_ts": nil, "cfmt_ps": nil}
	return map[string]any{
		"tbls_bc2":   map[string]any{"clr_type": 0, "hclr_color": "#000000"},
		"tbls_bw":    1,
		"tbls_cols":  map[string]any{"cv": map[string]any{"op": "set", "opValue": cols}},
		"tbls_ltr":   true,
		"tbls_al":    1,
		"tbls_in":    0,
		"tbls_emcid": nil,
		"tbls_emrk":  "",
		"tbls_emoid": nil,
		"tbls_dshb":  false,
		"tbls_dsvb":  false,
		"tbls_esfc":  false,
		"tbls_esfr":  false,
		"tbls_eslc":  false,
		"tbls_eslr":  false,
		"tbls_cfb1h": nullCfmt, "tbls_cfb1v": nullCfmt,
		"tbls_cfb2h": nullCfmt, "tbls_cfb2v": nullCfmt,
		"tbls_cffc": nullCfmt, "tbls_cffr": nullCfmt,
		"tbls_cflc": nullCfmt, "tbls_cflr": nullCfmt,
		"tbls_cfnec": nullCfmt, "tbls_cfnwc": nullCfmt,
		"tbls_cfsec": nullCfmt, "tbls_cfswc": nullCfmt,
		"tbls_cfwt": nullCfmt,
		"tbls_tt":   0,
		"tbls_vn":   0,
		"tbls_pt":   0,
		"tbls_ftp": map[string]any{
			"ft_p": map[string]any{
				"p_hp": map[string]any{"hp_rt": 1, "hp_t": 1, "hp_a": 0, "hp_lo": 0},
				"p_vp": map[string]any{"vp_rt": 1, "vp_t": 1, "vp_a": 0, "vp_to": 0},
				"p_tw": map[string]any{"tw_t": 2, "tw_wd": 2},
				"p_bd": false,
			},
			"ft_mt": 9, "ft_mb": 9, "ft_ml": 9, "ft_mr": 9,
		},
		"tbls_tblid": tableID,
	}
}

func newRowStyle() map[string]any {
	return map[string]any{
		"row_mh":   0,
		"row_th":   false,
		"row_cs":   false,
		"row_trid": map[string]any{"ttid_ids": "", "ttid_idt": 0},
		"row_tr":   map[string]any{"tr_itr": false},
		"row_ich":  false,
	}
}

func newCellStyle(isHeader bool) map[string]any {
	bgColor := ""
	cellVA := 2
	cellVAI := false
	if isHeader {
		bgColor = "#f3f3f3"
		cellVA = 1
		cellVAI = true
	}
	nb := map[string]any{
		"brdr_c2": map[string]any{"clr_type": 0, "hclr_color": nil},
		"brdr_w":  0, "brdr_ls": 0, "brdr_s": 0,
	}
	return map[string]any{
		"cell_bgc2": map[string]any{"clr_type": 0, "hclr_color": bgColor},
		"cell_pt":   5, "cell_pb": 5, "cell_pl": 5, "cell_pr": 5,
		"cell_va":     cellVA,
		"cell_bgc2_i": false,
		"cell_pt_i":   false, "cell_pb_i": false, "cell_pl_i": false, "cell_pr_i": false,
		"cell_va_i": cellVAI,
		"cell_cs":   1, "cell_rs": 1,
		"cell_edc": nil, "cell_esc": nil,
		"cell_bt": nb, "cell_bb": nb, "cell_bl": nb, "cell_br": nb,
		"cell_bt_i": true, "cell_bb_i": true, "cell_bl_i": true, "cell_br_i": true,
	}
}

// --------------------------------------------------------------------------
// AST Walker
// --------------------------------------------------------------------------

type walkerContext struct {
	b *builder

	headingLevel int
	headingID    string

	inList   bool
	listNest int
	listID   *string

	blockquoteDepth int

	inTable       bool
	inTableHeader bool
	tableNumCols  int

	// mdtog directive state
	mdtog mdtogState

	// headingTextBuf accumulates the plain text of the heading being walked
	// so we can look up its pre-scanned ps_hdid when leaving the node.
	headingTextBuf strings.Builder
}

func (b *builder) parseAndBuild(md []byte) error {
	// Pre-scan headings: assign IDs and build reference-link definitions so
	// that bare [Heading Text] references in the body resolve to anchors.
	defs, refBytes := prescanHeadings(md)
	b.headingDefs = defs

	// Prepend the reference definitions to the markdown before parsing.
	// goldmark treats [key]: url lines as link definitions (not visible text).
	var src []byte
	if len(refBytes) > 0 {
		src = append(refBytes, md...)
	} else {
		src = md
	}
	b.source = src

	gm := goldmark.New(
		goldmark.WithExtensions(
			extension.Strikethrough,
			extension.Table,
		),
	)

	reader := text.NewReader(src)
	doc := gm.Parser().Parse(reader)

	// If the markdown has explicit begin/end section markers, start inactive
	// so only content between <!-- mdtog begin --> and <!-- mdtog end --> is
	// included. Without any markers the whole document is processed.
	ctx := &walkerContext{
		b:     b,
		mdtog: mdtogState{active: !hasMdtogSections(md)},
	}
	return ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		return ctx.visit(n, entering)
	})
}

func (ctx *walkerContext) visit(n ast.Node, entering bool) (ast.WalkStatus, error) {
	b := ctx.b

	// ── Step 1: always intercept HTML comments for mdtog directives ─────────
	// These run regardless of active state and suppress any visual output.
	switch node := n.(type) {
	case *ast.HTMLBlock:
		if entering {
			var sb strings.Builder
			for i := 0; i < node.Lines().Len(); i++ {
				seg := node.Lines().At(i)
				sb.Write(seg.Value(b.source))
			}
			if d, ok := parseMdtogComment(sb.String()); ok {
				ctx.mdtog.apply(d)
			}
		}
		return ast.WalkSkipChildren, nil // never emit raw HTML

	case *ast.RawHTML:
		if entering {
			var sb strings.Builder
			for i := 0; i < node.Segments.Len(); i++ {
				seg := node.Segments.At(i)
				sb.Write(seg.Value(b.source))
			}
			if d, ok := parseMdtogComment(sb.String()); ok {
				ctx.mdtog.apply(d)
			}
		}
		return ast.WalkContinue, nil // inline; no children

	case *ast.Document:
		return ast.WalkContinue, nil // always walk the root
	}

	// ── Step 2: skip all other content when inactive ──────────────────────
	if !ctx.mdtog.active {
		if entering {
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	}

	// ── Step 3: normal content processing ────────────────────────────────
	switch node := n.(type) {

	// ── Block nodes ──────────────────────────────────────────────────────────

	case *ast.Heading:
		if entering {
			ctx.headingLevel = ctx.mdtog.shiftHeading(node.Level)
			ctx.headingTextBuf.Reset()
			ctx.headingID = "" // resolved when leaving
			b.headingLevel = ctx.headingLevel
			b.lastText = nil
		} else {
			// Resolve the ps_hdid by looking up the accumulated heading text.
			plain := stripInlineMarkdown(ctx.headingTextBuf.String())
			if hdid, ok := b.headingDefs[plain]; ok {
				ctx.headingID = hdid
			} else {
				ctx.headingID = generateHeadingID() // fallback
			}
			b.emitNewline(ctx.headingLevel, ctx.headingID, 0, nil, 0)
			ctx.headingLevel = 0
			b.headingLevel = 0
		}

	case *ast.Paragraph:
		if entering {
			// Add a blank paragraph before this paragraph when the immediately
			// preceding sibling block was a table or list (those don't carry a
			// trailing blank line of their own).
			if !ctx.inTable && ctx.listID == nil {
				switch n.PreviousSibling().(type) {
				case *extast.Table, *ast.List:
					b.emitNewline(0, "", 0, nil, 0)
				}
			}
		}
		if !entering {
			indentLeft := float64(ctx.blockquoteDepth) * 36
			b.emitNewline(0, "", indentLeft, ctx.listID, ctx.listNest)
			// Add a blank separator only when the very next sibling is also a
			// paragraph — not when followed by a heading, list, table, etc.
			if ctx.listID == nil && !ctx.inTable {
				if _, ok := n.NextSibling().(*ast.Paragraph); ok {
					b.emitNewline(0, "", 0, nil, 0)
				}
			}
		}

	case *ast.TextBlock:
		// Used by goldmark for tight list items (no blank lines between items).
		if !entering {
			indentLeft := float64(ctx.blockquoteDepth) * 36
			b.emitNewline(0, "", indentLeft, ctx.listID, ctx.listNest)
		}

	case *ast.Blockquote:
		if entering {
			ctx.blockquoteDepth++
		} else {
			ctx.blockquoteDepth--
		}

	case *ast.List:
		if entering {
			ctx.inList = true
			ctx.listNest++
			if ctx.listNest == 1 {
				listID := ctx.newListEntity(node.IsOrdered())
				ctx.listID = &listID
			}
		} else {
			ctx.listNest--
			if ctx.listNest == 0 {
				ctx.inList = false
				ctx.listID = nil
			}
		}

	case *ast.ListItem:
		if entering {
			b.inline = inlineState{}
			b.lastText = nil
		}

	case *ast.CodeBlock, *ast.FencedCodeBlock:
		if entering {
			var lines *text.Segments
			switch cn := node.(type) {
			case *ast.CodeBlock:
				lines = cn.Lines()
			case *ast.FencedCodeBlock:
				lines = cn.Lines()
			}
			strs := make([]string, lines.Len())
			for i := 0; i < lines.Len(); i++ {
				seg := lines.At(i)
				strs[i] = strings.TrimRight(string(seg.Value(b.source)), "\n")
			}
			b.emitCodeBlock(strs)
			return ast.WalkSkipChildren, nil
		}

	case *ast.ThematicBreak:
		if entering {
			b.emitText("────────────────────")
			b.emitNewline(0, "", 0, nil, 0)
		}

	// ── Inline nodes ─────────────────────────────────────────────────────────

	case *ast.Text:
		if entering {
			seg := node.Segment
			raw := strings.TrimSuffix(string(seg.Value(b.source)), "\n")
			b.emitText(raw)
			// Also collect into headingTextBuf so the heading's ps_hdid can be
			// looked up by text when the heading node is left.
			if ctx.headingLevel > 0 {
				ctx.headingTextBuf.WriteString(raw)
			}
			if node.HardLineBreak() {
				b.emitNewline(ctx.headingLevel, ctx.headingID, 0, ctx.listID, ctx.listNest)
				b.lastText = nil
			} else if node.SoftLineBreak() {
				b.emitChar(' ')
			}
		}

	case *ast.String:
		if entering {
			b.emitText(string(node.Value))
		}

	case *ast.Emphasis:
		if node.Level == 1 {
			b.inline.italic = entering
		} else {
			b.inline.bold = entering
		}

	case *extast.Strikethrough:
		b.inline.strikethrough = entering

	case *ast.CodeSpan:
		b.inline.code = entering
		b.lastText = nil

	case *ast.Link:
		if entering {
			dest := string(node.Destination)
			// Rewrite any #heading=h.xxx link whose text matches one of our
			// pre-scanned headings, so the anchor stays valid after pasting
			// into a new document with freshly generated heading IDs.
			if strings.Contains(dest, "#heading=") {
				linkText := collectNodeText(n, b.source)
				if hdid, ok := b.headingIDByText(linkText); ok {
					dest = "?tab=t.0#heading=" + hdid
				}
			}
			b.inline.linkURL = dest
		} else {
			b.inline.linkURL = ""
		}

	case *ast.AutoLink:
		if entering {
			b.inline.linkURL = string(node.URL(b.source))
		} else {
			b.inline.linkURL = ""
		}

	case *ast.RawHTML:
		// handled in step 1 above

	case *ast.HTMLBlock:
		// handled in step 1 above

	// ── Table nodes ───────────────────────────────────────────────────────────

	case *extast.Table:
		if entering {
			// Count columns from the first row/header.
			numCols := 0
			if first := node.FirstChild(); first != nil {
				for cell := first.FirstChild(); cell != nil; cell = cell.NextSibling() {
					numCols++
				}
			}
			ctx.tableNumCols = numCols
			ctx.inTable = true
			b.records = append(b.records, charRecord{
				r:   runeTableStart,
				tbl: newTblStyle(numCols, generateTableID()),
			})
		} else {
			b.records = append(b.records, charRecord{r: runeTableEnd})
			ctx.inTable = false
			b.lastText = nil
			b.lastLinkURL = ""
		}

	case *extast.TableHeader:
		if entering {
			ctx.inTableHeader = true
			b.inline.inTableHeader = true
			b.records = append(b.records, charRecord{r: runeRowStart, row: newRowStyle()})
		} else {
			ctx.inTableHeader = false
			b.inline.inTableHeader = false
		}

	case *extast.TableRow:
		if entering {
			b.records = append(b.records, charRecord{r: runeRowStart, row: newRowStyle()})
		}

	case *extast.TableCell:
		if entering {
			b.records = append(b.records, charRecord{
				r:    runeCellStart,
				cell: newCellStyle(ctx.inTableHeader),
			})
			b.lastText = nil
		} else {
			// Table cell paragraph style: single line-spacing (not 1.15).
			cellPS := normalParaStyle()
			cellPS.LineSpacing = 1.0
			cellPS.LineSpacingMode = 0
			b.records = append(b.records, charRecord{
				r:    '\n',
				para: cellPS,
				list: normalListStyle(nil, 0),
			})
			b.lastText = nil
			b.lastLinkURL = ""
		}
	}

	return ast.WalkContinue, nil
}

// newListEntity creates a list entity in the correct le_nb format and returns its ID.
// nest is 0-based (top level = 0).
func (ctx *walkerContext) newListEntity(ordered bool) string {
	id := generateKixID()

	// Bullet glyphs cycle: ●, ○, ■ (U+25CF, U+25CB, U+25A0)
	bulletGlyphs := []string{"\u25cf", "\u25cb", "\u25a0"}

	// Inherited text style for the bullet/number glyph — all fields inherited
	// from the paragraph except underline (explicitly not-underlined).
	bulletTS := makeTextStyle("Arial", 11, false, false, false, false, "#000000", "")
	bulletTS.BoldI = true
	bulletTS.FontSizeI = true
	bulletTS.FontFamilyI = true
	bulletTS.ItalicI = true
	bulletTS.SmallCapsI = true
	bulletTS.StrikethroughI = true
	bulletTS.UnderlineI = false // explicitly not-underlined
	bulletTS.VerticalAlignI = true
	bulletTS.BgColorI = true
	bulletTS.FgColorI = true

	levels := make(map[string]any, 9)
	for i := 0; i < 9; i++ {
		// b_ifl = absolute bullet indent: 18, 54, 90, … (18 + 36*i)
		// b_il  = absolute text indent:   36, 72, 108, … (36 + 36*i)
		b_ifl := float64(18 + 36*i)
		b_il := float64(36 + 36*i)

		var b_gs string
		var b_gf string
		var b_gt int
		if ordered {
			b_gs = "1"
			b_gf = fmt.Sprintf("%%LATIN_NUMBER_%d%%.", i)
			b_gt = 2 // ordered/decimal
		} else {
			b_gs = bulletGlyphs[i%3]
			b_gf = fmt.Sprintf("%%%d", i)
			b_gt = 9 // unordered bullet
		}

		levels[fmt.Sprintf("nl_%d", i)] = map[string]any{
			"b_a":   0,
			"b_ifl": b_ifl,
			"b_il":  b_il,
			"b_gt":  b_gt,
			"b_sn":  1,
			"b_ts":  bulletTS,
			"b_gf":  b_gf,
			"b_gs":  b_gs,
		}
	}

	ctx.b.entityMap[id] = map[string]any{"le_nb": levels}
	ctx.b.entityTypes[id] = "list"
	return id
}

// headingIDByText returns the pre-scanned ps_hdid for the heading whose
// plain text matches s (case-insensitive).
func (b *builder) headingIDByText(s string) (string, bool) {
	plain := stripInlineMarkdown(strings.TrimSpace(s))
	// Exact key lookup first.
	if id, ok := b.headingDefs[plain]; ok {
		return id, true
	}
	// Case-insensitive fallback.
	plainLower := strings.ToLower(plain)
	for k, id := range b.headingDefs {
		if strings.ToLower(k) == plainLower {
			return id, true
		}
	}
	return "", false
}

// collectNodeText walks a node's descendants and concatenates all Text content.
func collectNodeText(n ast.Node, src []byte) string {
	var sb strings.Builder
	ast.Walk(n, func(child ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || child == n {
			return ast.WalkContinue, nil
		}
		if t, ok := child.(*ast.Text); ok {
			sb.Write(t.Segment.Value(src))
		}
		if s, ok := child.(*ast.String); ok {
			sb.Write(s.Value)
		}
		return ast.WalkContinue, nil
	})
	return strings.TrimSpace(sb.String())
}

// --------------------------------------------------------------------------
// Resolved document assembly
// --------------------------------------------------------------------------

func (b *builder) buildResolved() resolvedDoc {
	n := len(b.records)

	var sb strings.Builder
	sb.Grow(n)
	for _, rec := range b.records {
		sb.WriteRune(rec.r)
	}

	// Per-character style arrays (all length n, nil = null/inherit).
	bookmarkRange := make([]any, n)
	cellStyles := make([]any, n)
	codeSnippet := make([]any, n)
	comment := make([]any, n)
	docoAnchor := make([]any, n)
	linkStyles := make([]any, n)
	listStyles := make([]any, n)
	namedRange := make([]any, n)
	paraStyles := make([]any, n)
	rowStyles := make([]any, n)
	tblStyles := make([]any, n)
	textStyles := make([]any, n)

	for i, rec := range b.records {
		if rec.text != nil {
			textStyles[i] = rec.text
		}
		if rec.para != nil {
			paraStyles[i] = rec.para
		}
		if rec.list != nil {
			listStyles[i] = rec.list
		}
		if rec.link != nil {
			linkStyles[i] = rec.link
		}
		if rec.docoAnchor != nil {
			docoAnchor[i] = rec.docoAnchor
		}
		if rec.bookmarkRange != nil {
			bookmarkRange[i] = rec.bookmarkRange
		}
		if rec.namedRange != nil {
			namedRange[i] = rec.namedRange
		}
		if rec.comment != nil {
			comment[i] = rec.comment
		}
		if rec.codeSnippet != nil {
			codeSnippet[i] = rec.codeSnippet
		}
		if rec.cell != nil {
			cellStyles[i] = rec.cell
		}
		if rec.row != nil {
			rowStyles[i] = rec.row
		}
		if rec.tbl != nil {
			tblStyles[i] = rec.tbl
		}
	}

	// Ensure position 0 always has a bookmark_range and doco_anchor.
	if n > 0 {
		if bookmarkRange[0] == nil {
			bookmarkRange[0] = &BookmarkRangeJSON{
				ID: CVValueJSON{CV: CVOpJSON{Op: "set", OpValue: []any{}}},
			}
		}
		if docoAnchor[0] == nil {
			docoAnchor[0] = &DocoAnchorJSON{
				Anchor: CVValueJSON{CV: CVOpJSON{Op: "set", OpValue: []any{}}},
			}
		}
	}

	styleSlices := []styleSlice{
		{Type: "autogen", Styles: []any{}},
		{Type: "bookmark_range", Styles: bookmarkRange},
		{Type: "cell", Styles: cellStyles},
		{Type: "code_snippet", Styles: codeSnippet},
		{Type: "collapsed_heading", Styles: []any{}},
		{Type: "column_sector", Styles: []any{}},
		{Type: "comment", Styles: comment},
		{Type: "doco_anchor", Styles: docoAnchor},
		{Type: "document", Styles: []any{}},
		{Type: "equation", Styles: []any{}},
		{Type: "equation_function", Styles: []any{}},
		{Type: "esignature_signers", Styles: []any{}},
		{Type: "field", Styles: []any{}},
		{Type: "footnote", Styles: []any{}},
		{Type: "headings", Styles: []any{}},
		{Type: "horizontal_rule", Styles: []any{}},
		{Type: "ignore_spellcheck", Styles: []any{
			map[string]any{"isc_osh": nil, "isc_smer": true},
		}},
		{Type: "import_warnings", Styles: []any{
			map[string]any{"iws_iwids": map[string]any{"cv": map[string]any{"op": "set", "opValue": []any{}}}},
		}},
		{Type: "language", Styles: []any{}},
		{Type: "link", Styles: linkStyles},
		{Type: "list", Styles: listStyles},
		{Type: "markup", Styles: []any{
			map[string]any{"ms_id": map[string]any{"cv": map[string]any{"op": "set", "opValue": []any{}}}},
		}},
		{Type: "named_range", Styles: namedRange},
		{Type: "paragraph", Styles: paraStyles},
		{Type: "row", Styles: rowStyles},
		{Type: "suppress_feature", Styles: []any{
			map[string]any{"sfs_sst": false},
		}},
		{Type: "tbl", Styles: tblStyles},
		{Type: "text", Styles: textStyles},
	}

	return resolvedDoc{
		Spacers:             sb.String(),
		StyleSlices:         styleSlices,
		MetaStyleSlices:     buildMetaStyleSlices(),
		SuggestedInsertions: suggestionsSlice{Suggestions: []any{}},
		SuggestedDeletions:  suggestionsSlice{Suggestions: []any{}},
		EntityPositionMap:   map[string]any{},
		EntityMap:           b.entityMap,
		EntityTypeMap:       b.entityTypes,
		DrawingRevisionMap:  map[string]any{},
		RelatedDocSlices:    map[string]any{},
		NestedModelMap:      map[string]any{},
	}
}

// buildMetaStyleSlices returns the standard document-level metastyle slices.
func buildMetaStyleSlices() []metaStyleSlice {
	cvSet := func() map[string]any {
		return map[string]any{"cv": map[string]any{"op": "set", "opValue": []any{}}}
	}
	return []metaStyleSlice{
		{Type: "ai_suggestion", Styles: []any{
			map[string]any{"aiss_sm": nil},
		}},
		{Type: "autocorrect", Styles: []any{
			map[string]any{
				"ac_ot": nil, "ac_ct": nil, "ac_type": nil,
				"ac_sm": map[string]any{"asm_s": 0, "asm_rl": 0, "asm_l": ""},
				"ac_id": "",
			},
		}},
		{Type: "collapsed_content", Styles: []any{
			map[string]any{"colc_icc": false},
		}},
		{Type: "composing_decoration", Styles: []any{
			map[string]any{
				"cd_u":   false,
				"cd_bgc": map[string]any{"clr_type": 0, "hclr_color": nil},
			},
		}},
		{Type: "composing_region", Styles: []any{
			map[string]any{"cr_c": false},
		}},
		{Type: "draft_comment", Styles: []any{
			map[string]any{"dcs_cids": cvSet()},
		}},
		{Type: "ignore_word", Styles: []any{
			map[string]any{"iwos_i": false},
		}},
		{Type: "on_canvas_nudges", Styles: []any{
			map[string]any{"ocn_sttc": 0, "ocn_tdsm": nil, "ocn_tfsm": nil},
		}},
		{Type: "revision_diff", Styles: []any{
			map[string]any{"revdiff_dt": 0, "revdiff_a": "", "revdiff_aid": ""},
		}},
		{Type: "spellcheck", Styles: []any{
			map[string]any{
				"sc_id": "", "sc_ow": nil, "sc_sl": nil,
				"sc_sugg": cvSet(), "sc_sm": cvSet(),
			},
		}},
		{Type: "voice_corrections", Styles: []any{
			map[string]any{"vcs_c": cvSet(), "vcs_id": ""},
		}},
		{Type: "voice_dotted_span", Styles: []any{
			map[string]any{"vdss_p": nil, "vdss_id": ""},
		}},
	}
}
