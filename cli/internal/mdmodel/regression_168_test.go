package mdmodel

import "testing"

func TestNormalizeHeaderUsesUnicodeWhitespace(t *testing.T) {
	if got := NormalizeHeader("Peer\u00a0carrier"); got != "peer carrier" {
		t.Fatalf("NormalizeHeader = %q, want %q", got, "peer carrier")
	}
}

func TestDecodeTextUsesPythonReplacementSubparts(t *testing.T) {
	cases := []struct {
		raw  []byte
		want string
	}{
		{[]byte{'x', 0xe2, 0x82}, "x\ufffd"},
		{[]byte{0xe2, 0x28, 0xa1}, "\ufffd(\ufffd"},
		{[]byte{0xe0, 0x80}, "\ufffd\ufffd"},
		{[]byte{0xed, 0xa0, 0x80}, "\ufffd\ufffd\ufffd"},
		{[]byte{0xf0, 0x90, 0x80}, "\ufffd"},
	}
	for _, tc := range cases {
		if got := DecodeText(tc.raw); got != tc.want {
			t.Errorf("DecodeText(%x) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}
