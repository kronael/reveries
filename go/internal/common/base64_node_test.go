package common

import (
	"encoding/hex"
	"testing"
)

func TestDecodeBase64NodeMatchesBufferFrom(t *testing.T) {
	// Expected bytes come from Buffer.from(input, 'base64') on Node 22.
	cases := []struct {
		input string
		want  string
	}{
		{"YWxpY2U6c2VjcmV0", "616c6963653a736563726574"},
		{"YWxpY2U6c2VjcmV0=", "616c6963653a736563726574"},
		{"YWxpY2U6c2Vj", "616c6963653a736563"},
		{"YWxpY2U6c2VjcmV", "616c6963653a7365637265"},
		{"YWxp-_-_", "616c69fbffbf"},
		{"YWxp+/+/", "616c69fbffbf"},
		{"YWxp Y2U6", "616c6963653a"},
		{"YW*pY2U6c2Vj", "616a58d94e9cd958"},
		{"YWxp=Y2U6", "616c69"},
		{"YWJj\nZGVm", "616263646566"},
		{"YQ==", "61"},
		{"YQ", "61"},
		{"Og==", "3a"},
		{"Y", ""},
		{"", ""},
	}
	for _, test := range cases {
		got := hex.EncodeToString(DecodeBase64Node(test.input))
		if got != test.want {
			t.Errorf("DecodeBase64Node(%q) = %s, want %s", test.input, got, test.want)
		}
	}
}

func TestDecodeUTF8ReplacesInvalidSequences(t *testing.T) {
	cases := map[string]string{
		"plain":            "plain",
		"caf\xc3\xa9":      "café",
		"a\xffb":           "a�b",
		"a\xe2\x82":        "a�",
		"\xf0\x9f\x98\x80": "\U0001F600",
	}
	for input, want := range cases {
		if got := DecodeUTF8([]byte(input)); got != want {
			t.Errorf("DecodeUTF8(%q) = %q, want %q", input, got, want)
		}
	}
}
