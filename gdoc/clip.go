package gdoc

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"unicode/utf16"
)

// EncodeClipboard wraps a GDOCS JSON payload in the FF
// application/x-moz-custom-clipdata binary format.
//
// The format consists of two sequential frames concatenated:
//
// Frame 1 (main document):
//
//	[4 bytes BE] count=1
//	[4 bytes BE] byte length of format string (UTF-16 LE)
//	[n bytes]    format string in UTF-16 LE
//	[4 bytes BE] byte length of data (UTF-16 LE)
//	[n bytes]    data in UTF-16 LE
//
// Frame 2 (clip ID, matches FF behaviour):
//
//	[4 bytes BE] count=1
//	[4 bytes BE] byte length of format string
//	[n bytes]    format string
//	[4 bytes BE] byte length of data
//	[n bytes]    data
//	[4 bytes BE] 0x00000000  (frame terminator)
func EncodeClipboard(gdocJSON []byte) ([]byte, error) {
	clipID, err := generateClipID()
	if err != nil {
		return nil, err
	}

	var buf []byte

	// Frame 1: main document (count=1)
	buf = binary.BigEndian.AppendUint32(buf, 1)
	buf = appendEntry(buf,
		"application/x-vnd.google-docs-document-slice-clip+wrapped",
		string(gdocJSON))

	// Frame 2: internal clip ID (count=1 + null terminator)
	buf = binary.BigEndian.AppendUint32(buf, 1)
	buf = appendEntry(buf,
		"application/x-vnd.google-docs-internal-clip-id",
		clipID)
	buf = binary.BigEndian.AppendUint32(buf, 0) // frame terminator

	return buf, nil
}

// appendEntry appends a single format+data entry (without a count header).
func appendEntry(buf []byte, format, data string) []byte {
	fmtUTF16 := encodeUTF16LE(format)
	dataUTF16 := encodeUTF16LE(data)
	buf = binary.BigEndian.AppendUint32(buf, uint32(len(fmtUTF16)))
	buf = append(buf, fmtUTF16...)
	buf = binary.BigEndian.AppendUint32(buf, uint32(len(dataUTF16)))
	buf = append(buf, dataUTF16...)
	return buf
}

// encodeUTF16LE converts a Go string to a UTF-16 LE byte slice (no BOM).
func encodeUTF16LE(s string) []byte {
	runes := []rune(s)
	u16 := utf16.Encode(runes)
	b := make([]byte, len(u16)*2)
	for i, v := range u16 {
		binary.LittleEndian.PutUint16(b[i*2:], v)
	}
	return b
}

// MarshalGDocJSON produces the outerDoc JSON that goes into the clipboard.
func MarshalGDocJSON(resolved resolvedDoc) ([]byte, error) {
	// Marshal the inner document
	inner := innerDoc{
		Resolved:        resolved,
		AutotextContent: map[string]any{},
	}
	innerJSON, err := json.Marshal(inner)
	if err != nil {
		return nil, fmt.Errorf("marshaling inner doc: %w", err)
	}

	outer := outerDoc{
		DIH:  0,
		Data: string(innerJSON),
		EDI:  "",
		EDRK: "",
		DCT:  "kix",
		DS:   false,
		CSES: false,
		SM:   "other",
		SI:   "",
	}
	outerJSON, err := json.Marshal(outer)
	if err != nil {
		return nil, fmt.Errorf("marshaling outer doc: %w", err)
	}
	return outerJSON, nil
}
