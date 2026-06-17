package gdoc

// ColorJSON represents a GDOCS color value.
type ColorJSON struct {
	ClrType   int     `json:"clr_type"`
	HclrColor *string `json:"hclr_color"`
}

// CVOpJSON is the CRDT operation value used in various fields.
type CVOpJSON struct {
	Op      string `json:"op"`
	OpValue []any  `json:"opValue"`
}

type CVValueJSON struct {
	CV CVOpJSON `json:"cv"`
}

// TextStyleJSON represents inline text formatting.
type TextStyleJSON struct {
	Bold          bool      `json:"ts_bd"`
	FontSize      float64   `json:"ts_fs"`
	FontFamily    string    `json:"ts_ff"`
	Italic        bool      `json:"ts_it"`
	SmallCaps     bool      `json:"ts_sc"`
	Strikethrough bool      `json:"ts_st"`
	FontWeight    int       `json:"ts_tw"`
	Underline     bool      `json:"ts_un"`
	VerticalAlign string    `json:"ts_va"`
	BgColor       ColorJSON `json:"ts_bgc2"`
	FgColor       ColorJSON `json:"ts_fgc2"`
	// Inherited flags – false means explicitly set
	BoldI          bool `json:"ts_bd_i"`
	FontSizeI      bool `json:"ts_fs_i"`
	FontFamilyI    bool `json:"ts_ff_i"`
	ItalicI        bool `json:"ts_it_i"`
	SmallCapsI     bool `json:"ts_sc_i"`
	StrikethroughI bool `json:"ts_st_i"`
	UnderlineI     bool `json:"ts_un_i"`
	VerticalAlignI bool `json:"ts_va_i"`
	BgColorI       bool `json:"ts_bgc2_i"`
	FgColorI       bool `json:"ts_fgc2_i"`
}

// BorderJSON represents a paragraph border.
type BorderJSON struct {
	Color     ColorJSON `json:"brdr_c2"`
	Width     float64   `json:"brdr_w"`
	LineStyle int       `json:"brdr_ls"`
	Spacing   int       `json:"brdr_s"`
}

var nullBorder = &BorderJSON{
	Color:     ColorJSON{ClrType: 0, HclrColor: nil},
	Width:     0,
	LineStyle: 0,
	Spacing:   0,
}

// ParaStyleJSON represents paragraph-level formatting.
// It is attached to the '\n' terminator of each paragraph.
type ParaStyleJSON struct {
	Alignment             int         `json:"ps_al"`
	AvoidWidowsAndOrphans bool        `json:"ps_awao"`
	SectionDivider        any         `json:"ps_sd"`
	BorderBetween         *BorderJSON `json:"ps_bbtw"`
	BorderBottom          *BorderJSON `json:"ps_bb"`
	BorderLeft            *BorderJSON `json:"ps_bl"`
	BorderRight           *BorderJSON `json:"ps_br"`
	BorderTop             *BorderJSON `json:"ps_bt"`
	HeadingLevel          int         `json:"ps_hd"`
	HeadingID             string      `json:"ps_hdid"`
	FirstLineIndent       float64     `json:"ps_ifl"`
	IndentLeft            float64     `json:"ps_il"`
	IndentRight           float64     `json:"ps_ir"`
	KeepLinesTogether     bool        `json:"ps_klt"`
	KeepWithNext          bool        `json:"ps_kwn"`
	LeftToRight           bool        `json:"ps_ltr"`
	LineSpacing           float64     `json:"ps_ls"`
	LineSpacingMode       int         `json:"ps_lslm"`
	PageBreakBefore       bool        `json:"ps_pbb"`
	SpacingMode           int         `json:"ps_sm"`
	SpaceAfter            float64     `json:"ps_sa"`
	SpaceBefore           float64     `json:"ps_sb"`
	// Inherited flags
	AlignmentI         bool        `json:"ps_al_i"`
	AvoidWidowsI       bool        `json:"ps_awao_i"`
	SectionDividerI    bool        `json:"ps_sd_i"`
	BorderBetweenI     bool        `json:"ps_bbtw_i"`
	BorderBottomI      bool        `json:"ps_bb_i"`
	BorderLeftI        bool        `json:"ps_bl_i"`
	BorderRightI       bool        `json:"ps_br_i"`
	BorderTopI         bool        `json:"ps_bt_i"`
	FirstLineIndentI   bool        `json:"ps_ifl_i"`
	IndentLeftI        bool        `json:"ps_il_i"`
	IndentRightI       bool        `json:"ps_ir_i"`
	KeepLinesTogetherI bool        `json:"ps_klt_i"`
	KeepWithNextI      bool        `json:"ps_kwn_i"`
	LineSpacingI       bool        `json:"ps_ls_i"`
	LineSpacingModeI   bool        `json:"ps_lslm_i"`
	PageBreakBeforeI   bool        `json:"ps_pbb_i"`
	ReadingDirection   string      `json:"ps_rd"`
	SpacingModeI       bool        `json:"ps_sm_i"`
	SpaceAfterI        bool        `json:"ps_sa_i"`
	SpaceBeforeI       bool        `json:"ps_sb_i"`
	ShowHeadingDot     bool        `json:"ps_shd"`
	TabStops           CVValueJSON `json:"ps_ts"`
}

// ListStyleJSON represents list membership for a paragraph (on the '\n' char).
type ListStyleJSON struct {
	Nest      int            `json:"ls_nest"`
	ID        *string        `json:"ls_id"`
	Counter   any            `json:"ls_c"`
	TextStyle *TextStyleJSON `json:"ls_ts"`
}

// LinkStyleJSON represents a hyperlink (on the first char of linked text, null to reset).
type LinkStyleJSON struct {
	Link *LinkJSON `json:"lnks_link"`
}

type LinkJSON struct {
	LinkType int    `json:"lnk_type"`
	URL      string `json:"ulnk_url"`
}

// DocoAnchorJSON represents a heading anchor position.
type DocoAnchorJSON struct {
	Anchor CVValueJSON `json:"das_a"`
}

// BookmarkRangeJSON marks a bookmark range start/end.
type BookmarkRangeJSON struct {
	ID CVValueJSON `json:"brs_id"`
}

// NamedRangeJSON marks a named range.
type NamedRangeJSON struct {
	EntityID CVValueJSON `json:"nrs_ei"`
}

// CodeSnippetStyleJSON marks the start of a code block (placed on the \uEC03 rune).
type CodeSnippetStyleJSON struct {
	Level string `json:"cos_l"`
}

// CommentJSON marks a comment anchor.
type CommentJSON struct {
	ID CVValueJSON `json:"cs_id"`
}

// styleSlice is one entry in dsl_styleslices.
type styleSlice struct {
	Type   string `json:"stsl_type"`
	Styles []any  `json:"stsl_styles"`
}

// metaStyleSlice is one entry in dsl_metastyleslices.
type metaStyleSlice struct {
	Type   string `json:"stsl_type"`
	Styles []any  `json:"stsl_styles"`
}

// suggestionsSlice is dsl_suggestedinsertions / dsl_suggesteddeletions.
type suggestionsSlice struct {
	Suggestions []any `json:"sgsl_sugg"`
}

// resolvedDoc is the "resolved" object inside the inner JSON.
type resolvedDoc struct {
	Spacers             string            `json:"dsl_spacers"`
	StyleSlices         []styleSlice      `json:"dsl_styleslices"`
	MetaStyleSlices     []metaStyleSlice  `json:"dsl_metastyleslices"`
	SuggestedInsertions suggestionsSlice  `json:"dsl_suggestedinsertions"`
	SuggestedDeletions  suggestionsSlice  `json:"dsl_suggesteddeletions"`
	EntityPositionMap   map[string]any    `json:"dsl_entitypositionmap"`
	EntityMap           map[string]any    `json:"dsl_entitymap"`
	EntityTypeMap       map[string]string `json:"dsl_entitytypemap"`
	DrawingRevisionMap  map[string]any    `json:"dsl_drawingrevisionaccesstokenmap"`
	RelatedDocSlices    map[string]any    `json:"dsl_relateddocslices"`
	NestedModelMap      map[string]any    `json:"dsl_nestedmodelmap"`
}

// innerDoc is the `data` JSON value (double-encoded).
type innerDoc struct {
	Resolved        resolvedDoc    `json:"resolved"`
	AutotextContent map[string]any `json:"autotext_content"`
}

// outerDoc is the top-level clipboard JSON object.
type outerDoc struct {
	DIH  int64  `json:"dih"`
	Data string `json:"data"` // inner JSON as a string
	EDI  string `json:"edi"`
	EDRK string `json:"edrk"`
	DCT  string `json:"dct"`
	DS   bool   `json:"ds"`
	CSES bool   `json:"cses"`
	SM   string `json:"sm"`
	SI   string `json:"si"`
}
