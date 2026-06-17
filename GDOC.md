# GDOCS Clipboard Format

This document describes the binary format used by GDOCS when content is
copied from a document in FF on Linux (the
`application/x-moz-custom-clipdata` MIME type).  It was reverse-engineered by
examining `corpus/*/paste` files captured with:

```sh
wl-paste -t application/x-moz-custom-clipdata > example.paste
```

---

## Binary Container (`application/x-moz-custom-clipdata`)

The clipboard data is two sequential **frames** concatenated in a single blob.

### Frame layout

```
[4 bytes, big-endian uint32]  count = 1
[4 bytes, big-endian uint32]  byte length of format string (UTF-16 LE)
[n bytes]                     format string, UTF-16 LE (no BOM)
[4 bytes, big-endian uint32]  byte length of payload (UTF-16 LE)
[n bytes]                     payload, UTF-16 LE (no BOM)
```

### Frame 1 — main document

| Field      | Value |
|------------|-------|
| format     | `application/x-vnd.google-docs-document-slice-clip+wrapped` |
| payload    | Outer JSON (see below) |

### Frame 2 — clip identity

| Field      | Value |
|------------|-------|
| format     | `application/x-vnd.google-docs-internal-clip-id` |
| payload    | A UUID-like string, e.g. `54f4d6a5-7fff-fd57-f354-5f628d7d4555` |
| terminator | 4 zero bytes (`\x00\x00\x00\x00`) appended after the frame |

---

## Outer JSON

The UTF-16 LE payload of Frame 1 is a JSON object:

```json
{
  "dih":  0,
  "data": "<inner JSON, double-encoded as a string>",
  "edi":  "",
  "edrk": "",
  "dct":  "kix",
  "ds":   false,
  "cses": false,
  "sm":   "other",
  "si":   ""
}
```

| Field  | Meaning |
|--------|---------|
| `dih`  | Document instance hash (opaque integer; 0 is accepted on paste) |
| `data` | The **inner JSON** serialised as a string (i.e. double-encoded) |
| `edi`  | Editor instance token (empty string is accepted) |
| `edrk` | Editor document revision key (empty string is accepted) |
| `dct`  | Document content type — always `"kix"` for GDOCS |
| `ds`   | Unknown boolean flag |
| `cses` | Unknown boolean flag |
| `sm`   | Source mode — `"other"` for external paste |
| `si`   | Source info (empty string) |

---

## Inner JSON

Parsed from `outer.data`:

```json
{
  "resolved":       { … },
  "autotext_content": {}
}
```

All content lives under `resolved`.

---

## `resolved` object

```json
{
  "dsl_spacers":                  "<text string>",
  "dsl_styleslices":              [ … ],
  "dsl_metastyleslices":          [ … ],
  "dsl_suggestedinsertions":      { "sgsl_sugg": [] },
  "dsl_suggesteddeletions":       { "sgsl_sugg": [] },
  "dsl_entitypositionmap":        {},
  "dsl_entitymap":                { "<id>": { … } },
  "dsl_entitytypemap":            { "<id>": "<type>" },
  "dsl_drawingrevisionaccesstokenmap": {},
  "dsl_relateddocslices":         {},
  "dsl_nestedmodelmap":           {}
}
```

---

## `dsl_spacers` — the text backbone

A single string whose characters form the complete text of the document.
Every character in `dsl_spacers` has a corresponding position in each
style-slice array (all arrays are the same length as `dsl_spacers`).

### Special control characters

| Codepoint | Name            | Meaning |
|-----------|-----------------|---------|
| `U+000A`  | Paragraph end   | Terminates a paragraph, heading, list item, or table-cell paragraph. Every paragraph style and list style is attached to this character. |
| `U+0010`  | Table start     | Opens a table. Carries `tbl` style. |
| `U+0011`  | Table end       | Closes a table. |
| `U+0012`  | Row start       | Opens a table row. Carries `row` style. |
| `U+001C`  | Cell start      | Opens a table cell. Carries `cell` style. |
| `U+EC03`  | Code block open | Starts a fenced code block. Carries `code_snippet` style `{"cos_l":"Unset"}`. |
| `U+EC02`  | Code block close| Ends a fenced code block. |

### Structure examples

**Plain paragraphs:**
```
Hello world\n
Second paragraph\n
```

**Table (2 columns, 2 rows):**
```
\x10  \x12  \x1c  cell text\n  \x1c  cell text\n
      \x12  \x1c  cell text\n  \x1c  cell text\n  \x11
```

**Code block:**
```
\uEC03  line one\n  line two\n  \uEC02
```

---

## `dsl_styleslices` — per-character style arrays

An ordered array of slice objects.  Each slice covers all character positions:

```json
{ "stsl_type": "<type>", "stsl_styles": [ null, null, { … }, null, … ] }
```

`null` at position *i* means "inherit from the most recent non-null value to
the left."  Only the **first character of each styled run** needs a non-null
entry.

### Required slice types (in order)

| `stsl_type`          | Per-char or doc-level | Key positions |
|----------------------|-----------------------|---------------|
| `autogen`            | empty array           | — |
| `bookmark_range`     | per-char              | Position 0 always has `{"brs_id": {"cv":{"op":"set","opValue":[]}}}` |
| `cell`               | per-char              | Non-null at each `\x1c` |
| `code_snippet`       | per-char              | Non-null at each `\uEC03` |
| `collapsed_heading`  | empty array           | — |
| `column_sector`      | empty array           | — |
| `comment`            | per-char              | Non-null for comment anchors |
| `doco_anchor`        | per-char              | Non-null at position 0 and at heading first-chars |
| `document`           | empty array           | — |
| `equation`           | empty array           | — |
| `equation_function`  | empty array           | — |
| `esignature_signers` | empty array           | — |
| `field`              | empty array           | — |
| `footnote`           | empty array           | — |
| `headings`           | empty array           | — |
| `horizontal_rule`    | empty array           | — |
| `ignore_spellcheck`  | 1-element             | `[{"isc_osh":null,"isc_smer":true}]` |
| `import_warnings`    | 1-element             | `[{"iws_iwids":{"cv":{"op":"set","opValue":[]}}}]` |
| `language`           | empty array           | — |
| `link`               | per-char              | Non-null at start/end of hyperlinks |
| `list`               | per-char              | Non-null at every `\n` |
| `markup`             | 1-element             | `[{"ms_id":{"cv":{"op":"set","opValue":[]}}}]` |
| `named_range`        | per-char              | Non-null for named-range anchors |
| `paragraph`          | per-char              | Non-null at every `\n` |
| `row`                | per-char              | Non-null at each `\x12` |
| `suppress_feature`   | 1-element             | `[{"sfs_sst":false}]` |
| `tbl`                | per-char              | Non-null at each `\x10` |
| `text`               | per-char              | Non-null at first character of each styled run |

---

## Text style (`ts_*`)

Attached to the **first character** of each inline run.

```json
{
  "ts_bd":    false,         "ts_bd_i":    false,
  "ts_fs":    11,            "ts_fs_i":    false,
  "ts_ff":    "Ubuntu Sans", "ts_ff_i":    false,
  "ts_it":    false,         "ts_it_i":    false,
  "ts_sc":    false,         "ts_sc_i":    false,
  "ts_st":    false,         "ts_st_i":    false,
  "ts_tw":    400,
  "ts_un":    false,         "ts_un_i":    false,
  "ts_va":    "nor",         "ts_va_i":    false,
  "ts_bgc2":  { "clr_type": 0, "hclr_color": null },    "ts_bgc2_i": false,
  "ts_fgc2":  { "clr_type": 0, "hclr_color": "#000000" }, "ts_fgc2_i": false
}
```

| Field    | Meaning |
|----------|---------|
| `ts_bd`  | Bold |
| `ts_fs`  | Font size in points |
| `ts_ff`  | Font family name |
| `ts_it`  | Italic |
| `ts_sc`  | Small caps |
| `ts_st`  | Strikethrough |
| `ts_tw`  | Font weight (400 = normal) |
| `ts_un`  | Underline |
| `ts_va`  | Vertical alignment: `"nor"` / `"sub"` / `"sup"` |
| `ts_bgc2`| Background colour (`hclr_color` is a hex string or `null`) |
| `ts_fgc2`| Foreground colour |
| `*_i`    | Inherited flag: `true` = inherit from paragraph/document default, `false` = explicitly set |

---

## Paragraph style (`ps_*`)

Attached to every **`\n`** character.

```json
{
  "ps_al":    0,      "ps_al_i":    false,
  "ps_awao":  false,  "ps_awao_i":  false,
  "ps_sd":    null,   "ps_sd_i":    false,
  "ps_bbtw":  null,   "ps_bbtw_i":  false,
  "ps_bb":    null,   "ps_bb_i":    false,
  "ps_bl":    null,   "ps_bl_i":    false,
  "ps_br":    null,   "ps_br_i":    false,
  "ps_bt":    null,   "ps_bt_i":    false,
  "ps_hd":    0,
  "ps_hdid":  "",
  "ps_ifl":   0,
  "ps_il":    0,      "ps_il_i":    false,
  "ps_ir":    0,      "ps_ir_i":    false,
  "ps_klt":   false,  "ps_klt_i":   false,
  "ps_kwn":   false,  "ps_kwn_i":   false,
  "ps_ltr":   true,
  "ps_ls":    1.15,   "ps_ls_i":    false,
  "ps_lslm":  1,      "ps_lslm_i":  false,
  "ps_pbb":   false,  "ps_pbb_i":   false,
  "ps_rd":    "",
  "ps_sm":    0,      "ps_sm_i":    false,
  "ps_sa":    0,      "ps_sa_i":    false,
  "ps_sb":    0,      "ps_sb_i":    false,
  "ps_shd":   false,
  "ps_ts":    { "cv": { "op": "set", "opValue": [] } }
}
```

| Field     | Meaning |
|-----------|---------|
| `ps_al`   | Text alignment: `0` = left, `1` = centre, `2` = right, `3` = justify |
| `ps_hd`   | Heading level: `0` = body text, `1`–`6` = H1–H6 |
| `ps_hdid` | Heading anchor ID, e.g. `"h.a1b2c3d4e5f6"` (used for internal links) |
| `ps_ifl`  | First-line (bullet/number) **absolute** left indent in points |
| `ps_il`   | Body text left indent in points (continuation lines) |
| `ps_ir`   | Right indent in points |
| `ps_ls`   | Line spacing multiplier (`1.15` = 115%) |
| `ps_lslm` | Line spacing mode: `0` = at least, `1` = exactly |
| `ps_sa`   | Space after paragraph in points |
| `ps_sb`   | Space before paragraph in points |
| `ps_sm`   | Spacing mode |
| `ps_klt`  | Keep lines together |
| `ps_kwn`  | Keep with next |
| `ps_pbb`  | Page break before |
| `ps_ltr`  | Left-to-right direction |
| `ps_bbtw` / `ps_bb` / `ps_bl` / `ps_br` / `ps_bt` | Borders (between, bottom, left, right, top) — each a `brdr_*` object |

### Heading paragraph style

Headings additionally set:

```json
{
  "ps_hd":   1,
  "ps_hdid": "h.a1b2c3d4e5f6",
  "ps_klt":  true,
  "ps_kwn":  true,
  "ps_sa":   8,
  "ps_sb":   16,
  "ps_sm":   1,
  "ps_ls":   1.0,
  "ps_bbtw": { "brdr_c2": { "clr_type": 0, "hclr_color": null }, "brdr_w": 0, "brdr_ls": 0, "brdr_s": 0 }
}
```

### Table-cell paragraph style

Inside table cells, use `ps_ls: 1.0` and `ps_lslm: 0` instead of the body
defaults.

---

## List style (`ls_*`)

Attached to every **`\n`** character.

```json
{
  "ls_nest": 0,
  "ls_id":   null,
  "ls_c":    null,
  "ls_ts":   { … text style … }
}
```

| Field     | Meaning |
|-----------|---------|
| `ls_nest` | Nesting depth, **0-based** (0 = top level, 1 = first indent, …) |
| `ls_id`   | List entity ID (from `dsl_entitymap`) or `null` for non-list paragraphs |
| `ls_c`    | Counter override (usually `null`) |
| `ls_ts`   | Text style for the bullet/number glyph (all `*_i` flags `true` except `ts_un_i: false`) |

### List paragraph indentation

For a list item at 0-based nesting level *n*:

| Property  | Value |
|-----------|-------|
| `ps_ifl`  | `18 + 36 × n` pt  (absolute position of the bullet/number) |
| `ps_il`   | `36 + 36 × n` pt  (absolute position of continuation text) |

---

## Link style (`lnks_*`)

Attached to the **first character** of linked text.  A `null` link resets
the link (must be emitted on the `\n` terminator if the paragraph ends
while a link is open).

```json
{ "lnks_link": { "lnk_type": 0, "ulnk_url": "https://example.com" } }
```

To clear a link:

```json
{ "lnks_link": null }
```

### Internal heading anchors

Links that target a heading within the same pasted document use a
document-relative URL:

```
?tab=t.0#heading=h.a1b2c3d4e5f6
```

The `h.a1b2c3d4e5f6` value must match the `ps_hdid` of the target heading's
`\n` character.

---

## Code-block styles

### `code_snippet` slice entry (on `\uEC03`)

```json
{ "cos_l": "Unset" }
```

### Text styles for code-block characters

| Position         | Font family    | Size | Colour    |
|------------------|----------------|------|-----------|
| Transition `\n`  | `Ubuntu Mono`  | 10pt | `#000000` |
| `\uEC03` marker  | `Ubuntu Mono`  | 10pt | `#188038` |
| Code content     | `Ubuntu Mono`  | 9pt  | `#188038` |
| `\uEC02` marker  | `Ubuntu Mono`  | 9pt  | `#188038` |
| Trailing `\n`    | `Ubuntu Mono`  | 10pt | `#000000` |

The **leading** transition `\n` is omitted; the preceding block's own
paragraph-terminating `\n` provides the one-line gap.

---

## Table styles

### `tbl` style (on `\x10`)

```json
{
  "tbls_bc2":    { "clr_type": 0, "hclr_color": "#000000" },
  "tbls_bw":     1,
  "tbls_cols":   { "cv": { "op": "set", "opValue": [
    { "col_wt": 0, "col_wv": 250, "col_tf": { "ttf_n": "", "ttf_vn": 0 }, "col_tdt": { "tdt_v": 0 } }
  ] } },
  "tbls_ltr":    true,
  "tbls_al":     1,
  "tbls_tblid":  "table.a1b2c3d4e5f6",
  … (many null/false optional fields)
}
```

`tbls_cols.cv.opValue` has one entry per column; `col_wv` is the column width
in points (default 250).

### `row` style (on `\x12`)

```json
{
  "row_mh":   0,
  "row_th":   false,
  "row_cs":   false,
  "row_trid": { "ttid_ids": "", "ttid_idt": 0 },
  "row_tr":   { "tr_itr": false },
  "row_ich":  false
}
```

### `cell` style (on `\x1c`)

```json
{
  "cell_bgc2":   { "clr_type": 0, "hclr_color": "#f3f3f3" },
  "cell_pt": 5, "cell_pb": 5, "cell_pl": 5, "cell_pr": 5,
  "cell_va":     1,
  "cell_va_i":   true,
  "cell_cs": 1, "cell_rs": 1,
  "cell_edc": null, "cell_esc": null,
  "cell_bt": { … border … }, "cell_bb": { … }, "cell_bl": { … }, "cell_br": { … },
  "cell_bt_i": true, "cell_bb_i": true, "cell_bl_i": true, "cell_br_i": true,
  … (false for all other _i flags)
}
```

| `cell_bgc2.hclr_color` | `cell_va` | `cell_va_i` | Usage |
|------------------------|-----------|-------------|-------|
| `"#f3f3f3"`            | `1` (top) | `true`      | Header row cell |
| `""`                   | `2` (mid) | `false`     | Data row cell |

---

## Entity map (`dsl_entitymap` / `dsl_entitytypemap`)

Used for list definitions.

### Entity type

```json
{ "kix.a1b2c3d4e5f6": "list" }
```

### List entity (`le_nb`)

```json
{
  "le_nb": {
    "nl_0": {
      "b_a":   0,
      "b_ifl": 18,
      "b_il":  36,
      "b_gt":  9,
      "b_sn":  1,
      "b_gf":  "%0",
      "b_gs":  "\u25cf",
      "b_ts":  { … text style, all *_i true except ts_un_i: false … }
    },
    "nl_1": { "b_ifl": 54, "b_il": 72, "b_gs": "\u25cb", "b_gf": "%1", … },
    "nl_2": { "b_ifl": 90, "b_il": 108, "b_gs": "\u25a0", "b_gf": "%2", … },
    … up to "nl_8"
  }
}
```

| Field   | Meaning |
|---------|---------|
| `b_a`   | Alignment (`0` = left) |
| `b_ifl` | Absolute bullet/number indent in points (`18 + 36 × level`) |
| `b_il`  | Absolute text-body indent in points (`36 + 36 × level`) |
| `b_gt`  | Glyph type: `9` = unordered bullet, `2` = ordered decimal |
| `b_sn`  | Start number (`1`) |
| `b_gf`  | Glyph format string (`"%0"`, `"%1"`, …) |
| `b_gs`  | Glyph character: `●` / `○` / `■` cycling for unordered |
| `b_ts`  | Text style for the glyph (all `*_i: true` except `ts_un_i: false`) |

---

## `dsl_metastyleslices`

Document-level editor metadata.  Each entry has a single-element
`stsl_styles` array with default values.  Required types (in order):

| `stsl_type`            | Default style object |
|------------------------|----------------------|
| `ai_suggestion`        | `{"aiss_sm": null}` |
| `autocorrect`          | `{"ac_ot":null,"ac_ct":null,"ac_type":null,"ac_sm":{"asm_s":0,"asm_rl":0,"asm_l":""},"ac_id":""}` |
| `collapsed_content`    | `{"colc_icc": false}` |
| `composing_decoration` | `{"cd_u":false,"cd_bgc":{"clr_type":0,"hclr_color":null}}` |
| `composing_region`     | `{"cr_c": false}` |
| `draft_comment`        | `{"dcs_cids":{"cv":{"op":"set","opValue":[]}}}` |
| `ignore_word`          | `{"iwos_i": false}` |
| `on_canvas_nudges`     | `{"ocn_sttc":0,"ocn_tdsm":null,"ocn_tfsm":null}` |
| `revision_diff`        | `{"revdiff_dt":0,"revdiff_a":"","revdiff_aid":""}` |
| `spellcheck`           | `{"sc_id":"","sc_ow":null,"sc_sl":null,"sc_sugg":{cv…},"sc_sm":{cv…}}` |
| `voice_corrections`    | `{"vcs_c":{cv…},"vcs_id":""}` |
| `voice_dotted_span`    | `{"vdss_p":null,"vdss_id":""}` |

---

## Shared sub-types

### Border object

```json
{
  "brdr_c2":  { "clr_type": 0, "hclr_color": null },
  "brdr_w":   0,
  "brdr_ls":  0,
  "brdr_s":   0
}
```

### CRDT set-value (`cv`)

Used in several fields where GDOCS stores a conflict-free set:

```json
{ "cv": { "op": "set", "opValue": [] } }
```

---

## Notes on ID formats

| Pattern          | Used for |
|------------------|----------|
| `h.xxxxxxxxxxxxxx` | Heading anchor (`ps_hdid`); 12 hex chars |
| `kix.xxxxxxxxxxxxxxxx` | List entity ID; 16 hex chars |
| `table.xxxxxxxxxxxx`  | Table entity ID; 12 hex chars |
| UUID-like string | Clip ID in Frame 2 |

Internal heading anchor URLs use a document-relative form:

```
?tab=t.0#heading=h.xxxxxxxxxxxxxx
```

Full URLs observed in practice include the GDOCS document ID:

```
https://docs.google.com/document/d/<docId>/edit?tab=t.0#heading=h.xxx
```
