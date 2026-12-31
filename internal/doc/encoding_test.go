package doc

import (
	"bytes"
	"testing"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestDecodeRecognisesBOMEncodings(t *testing.T) {
	cases := []struct {
		name string
		text string
		enc  Encoding
	}{
		{"utf8", "hello 世界\n", UTF8},
		{"utf8 bom", "hello 世界\n", UTF8BOM},
		{"utf16 le", "hello 世界\n", UTF16LE},
		{"utf16 be", "hello 世界\n", UTF16BE},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := Encode(tc.text, tc.enc)
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			text, enc := Decode(raw)
			if enc != tc.enc {
				t.Errorf("encoding = %v, want %v", enc, tc.enc)
			}
			if text != tc.text {
				t.Errorf("text = %q, want %q", text, tc.text)
			}
		})
	}
}

func TestDecodeLegacyChineseAndJapanese(t *testing.T) {
	gbk, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("中文记事本\n第二行"))
	if err != nil {
		t.Fatal(err)
	}
	if text, enc := Decode(gbk); enc != GB18030 || text != "中文记事本\n第二行" {
		t.Errorf("GBK: got %q as %v", text, enc)
	}

	sjis, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte("日本語のテキスト"))
	if err != nil {
		t.Fatal(err)
	}
	if text, enc := Decode(sjis); enc != ShiftJS || text != "日本語のテキスト" {
		t.Errorf("Shift-JIS: got %q as %v", text, enc)
	}
}

func TestDecodeLeavesUnknownBytesReadable(t *testing.T) {
	raw := []byte{0x00, 0x01, 0x02, 0xFF}
	text, enc := Decode(raw)
	if enc != UTF8 {
		t.Errorf("encoding = %v, want UTF-8 fallback", enc)
	}
	if text == "" {
		t.Error("fallback text is empty")
	}
}

func TestEncodeRoundTripsThroughDecode(t *testing.T) {
	texts := map[Encoding]string{
		UTF8:    "a\r\nb\n",
		UTF8BOM: "a\r\nb\n",
		UTF16LE: "a\r\nb\n",
		UTF16BE: "a\r\nb\n",
		GB18030: "中文；五笔\r\n第二行\n",
		ShiftJS: "日本語のテキスト\r\n",
	}
	for _, enc := range AllEncodings {
		want, ok := texts[enc]
		if !ok {
			continue
		}
		raw, err := Encode(want, enc)
		if err != nil {
			t.Fatalf("%v: %v", enc, err)
		}
		text, got := Decode(raw)
		if got != enc || text != want {
			t.Errorf("%v round trip: got %q as %v, want %q", enc, text, got, want)
		}
	}
}

func TestASCIIIsAlwaysUTF8(t *testing.T) {
	text, enc := Decode([]byte("plain ascii\n"))
	if enc != UTF8 || text != "plain ascii\n" {
		t.Errorf("got %q as %v", text, enc)
	}
}

func TestEncodeUnknownEncodingFails(t *testing.T) {
	if _, err := Encode("x", Encoding("ebcdic")); err == nil {
		t.Error("expected an error for an unknown encoding")
	}
}

func TestEncodeUTF8IsIdentity(t *testing.T) {
	raw, err := Encode("abc", UTF8)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, []byte("abc")) {
		t.Errorf("raw = %q", raw)
	}
}
