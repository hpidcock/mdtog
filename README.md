# mdtog — Markdown to GDOCS clipboard

`mdtog` converts Markdown to the GDOCS rich-paste clipboard format
(`application/x-moz-custom-clipdata`), so you can pipe Markdown directly into
a GDOCS document via `wl-copy` (Wayland) on Linux.

## Usage

```sh
# Pipe to Wayland clipboard (paste straight into GDOCS)
cat document.md | mdtog -o wl-copy
```

Then switch to your browser with GDOCS open and paste.

## Supported Markdown

| Feature | Notes |
|---|---|
| Headings H1–H6 | `# … ######` |
| Paragraphs | Plain text blocks |
| **Bold** | `**text**` / `__text__` |
| _Italic_ | `*text*` / `_text_` |
| ~~Strikethrough~~ | `~~text~~` |
| `Inline code` | Courier New monospace |
| Fenced / indented code blocks | Each line as a monospace paragraph |
| [Links](https://example.com) | URL preserved as hyperlink |
| Bullet lists | `- item`, nesting supported |
| Ordered lists | `1. item`, nesting supported |
| Blockquotes | `> text`, indented paragraph |
| Horizontal rules | Rendered as `────…────` |
| Hard / soft line breaks | Hard break starts a new paragraph |

Raw HTML blocks are ignored; inline HTML tags are stripped.

## Format notes

The binary format is `application/x-moz-custom-clipdata`:
two concatenated frames of `count=1, format-string, data` pairs, both
encoded as UTF-16 LE with big-endian length prefixes.  The inner payload is
a double-JSON-encoded GDOCS document slice containing parallel
per-character style arrays (`dsl_spacers` + `dsl_styleslices`).
