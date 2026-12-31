// Package doc holds Folio's document model: text encodings, file limits,
// and atomic persistence. It has no UI dependency and can be tested alone.
package doc

import (
	"bytes"
	"errors"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	xunicode "golang.org/x/text/encoding/unicode"
)

// Encoding names a byte encoding a document may be stored in.
type Encoding string

const (
	UTF8    Encoding = "utf-8"
	UTF8BOM Encoding = "utf-8-bom"
	UTF16LE Encoding = "utf-16le"
	UTF16BE Encoding = "utf-16be"
	GB18030 Encoding = "gb18030"
	Big5    Encoding = "big5"
	ShiftJS Encoding = "shift-jis"
)

var (
	bomUTF8    = []byte{0xEF, 0xBB, 0xBF}
	bomUTF16LE = []byte{0xFF, 0xFE}
	bomUTF16BE = []byte{0xFE, 0xFF}
)

// AllEncodings is the order the status bar cycles them in.
var AllEncodings = []Encoding{UTF8, UTF8BOM, UTF16LE, UTF16BE, GB18030, Big5, ShiftJS}

// Name is the label shown to the user.
func (e Encoding) Name() string {
	switch e {
	case UTF8:
		return "UTF-8"
	case UTF8BOM:
		return "UTF-8 BOM"
	case UTF16LE:
		return "UTF-16 LE"
	case UTF16BE:
		return "UTF-16 BE"
	case GB18030:
		return "GB18030"
	case Big5:
		return "Big5"
	case ShiftJS:
		return "Shift-JIS"
	}
	return string(e)
}

var errUnknownEncoding = errors.New("doc: unknown encoding")

// Decode turns raw file bytes into Go text. A byte order mark decides first;
// otherwise valid UTF-8 wins, then the legacy encodings are tried in order and
// accepted only when re-encoding reproduces the original bytes, so a wrong
// guess never silently corrupts text.
func Decode(data []byte) (string, Encoding) {
	switch {
	case bytes.HasPrefix(data, bomUTF8):
		return string(data[len(bomUTF8):]), UTF8BOM
	case bytes.HasPrefix(data, bomUTF16LE):
		if s, ok := decodeStrict(data[len(bomUTF16LE):], UTF16LE); ok {
			return s, UTF16LE
		}
	case bytes.HasPrefix(data, bomUTF16BE):
		if s, ok := decodeStrict(data[len(bomUTF16BE):], UTF16BE); ok {
			return s, UTF16BE
		}
	}
	if utf8.Valid(data) && controlShare(data) < 0.05 {
		return string(data), UTF8
	}
	// Chinese legacy files are mostly GB2312-compatible. Requiring that for
	// GB18030 first keeps Japanese Shift-JIS text from being read as GBK.
	order := []Encoding{Big5, ShiftJS, GB18030}
	if isGB2312(data) {
		order = []Encoding{GB18030, Big5, ShiftJS}
	}
	for _, enc := range order {
		if s, ok := decodeStrict(data, enc); ok {
			return s, enc
		}
	}
	return string(bytes.ToValidUTF8(data, []byte("\uFFFD"))), UTF8
}

// isGB2312 reports whether data consists only of ASCII and GB2312 two-byte
// sequences (lead A1-F7, trail A1-FE), the common subset of GBK.
func isGB2312(data []byte) bool {
	for i := 0; i < len(data); {
		b := data[i]
		if b < 0x80 {
			i++
			continue
		}
		if b < 0xA1 || b > 0xF7 || i+1 >= len(data) {
			return false
		}
		t := data[i+1]
		if t < 0xA1 || t > 0xFE {
			return false
		}
		i += 2
	}
	return true
}

// controlShare is the fraction of control characters other than \t \n \r.
func controlShare(data []byte) float32 {
	if len(data) == 0 {
		return 0
	}
	total, ctrl := 0, 0
	for i := 0; i < len(data); {
		r, n := utf8.DecodeRune(data[i:])
		i += n
		total++
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' {
			ctrl++
		}
	}
	if total == 0 {
		return 0
	}
	return float32(ctrl) / float32(total)
}

func decodeStrict(data []byte, enc Encoding) (string, bool) {
	var coder encoding.Encoding
	switch enc {
	case UTF16LE:
		coder = xunicode.UTF16(xunicode.LittleEndian, xunicode.IgnoreBOM)
	case UTF16BE:
		coder = xunicode.UTF16(xunicode.BigEndian, xunicode.IgnoreBOM)
	case GB18030:
		coder = simplifiedchinese.GB18030
	case Big5:
		coder = traditionalchinese.Big5
	case ShiftJS:
		coder = japanese.ShiftJIS
	default:
		return "", false
	}
	out, err := coder.NewDecoder().Bytes(data)
	if err != nil || bytes.IndexByte(out, 0) >= 0 || !utf8.Valid(out) {
		return "", false
	}
	if enc == UTF16LE || enc == UTF16BE {
		return string(out), true
	}
	back, err := coder.NewEncoder().Bytes(out)
	if err != nil || !bytes.Equal(back, data) {
		return "", false
	}
	return string(out), true
}

// Encode turns text into the bytes to write. Text keeps its own line endings;
// Encode only changes the character encoding.
func Encode(text string, enc Encoding) ([]byte, error) {
	switch enc {
	case UTF8, "":
		return []byte(text), nil
	case UTF8BOM:
		return append(append([]byte{}, bomUTF8...), text...), nil
	case UTF16LE:
		return encodeWith(text, xunicode.UTF16(xunicode.LittleEndian, xunicode.IgnoreBOM), bomUTF16LE)
	case UTF16BE:
		return encodeWith(text, xunicode.UTF16(xunicode.BigEndian, xunicode.IgnoreBOM), bomUTF16BE)
	case GB18030:
		return encodeWith(text, simplifiedchinese.GB18030, nil)
	case Big5:
		return encodeWith(text, traditionalchinese.Big5, nil)
	case ShiftJS:
		return encodeWith(text, japanese.ShiftJIS, nil)
	}
	return nil, errUnknownEncoding
}

func encodeWith(text string, coder encoding.Encoding, bom []byte) ([]byte, error) {
	body, err := coder.NewEncoder().Bytes([]byte(text))
	if err != nil {
		return nil, err
	}
	if len(bom) == 0 {
		return body, nil
	}
	return append(append([]byte{}, bom...), body...), nil
}
