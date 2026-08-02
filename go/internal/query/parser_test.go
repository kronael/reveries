package query

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestParseAndStringifyCorpus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		raw   string
		text  string
	}{
		{"foo", `{"type":"query","value":{"type":"value","value":"foo","col":1},"col":1}`, "foo"},
		{"foo or bar baz", `{"type":"query","value":{"type":"terms","value":[{"type":"or","value":[{"type":"value","value":"foo","col":1},{"type":"value","value":"bar","col":8}],"col":1},{"type":"value","value":"baz","col":12}],"col":1},"col":1}`, "terms(or(foo, bar), baz)"},
		{"foo bar or baz", `{"type":"query","value":{"type":"terms","value":[{"type":"value","value":"foo","col":1},{"type":"or","value":[{"type":"value","value":"bar","col":5},{"type":"value","value":"baz","col":12}],"col":5}],"col":1},"col":1}`, "terms(foo, or(bar, baz))"},
		{"not(foo bar)", `{"type":"query","value":{"type":"not","value":{"type":"terms","value":[{"type":"value","value":"foo","col":5},{"type":"value","value":"bar","col":9}],"col":5},"col":1},"col":1}`, "not(terms(foo, bar))"},
		{"order by date", `{"type":"query","orderBy":{"type":"orderBy","value":{"type":"orderKey","value":"date","col":10},"direction":false,"col":1},"col":1}`, "orderBy(date)"},
		{"foo order by COUNT(date) DESC", `{"type":"query","value":{"type":"value","value":"foo","col":1},"orderBy":{"type":"orderBy","value":{"type":"orderFn","fn":"COUNT","value":"date","col":14},"direction":"desc","col":5},"col":1}`, "foo orderBy(COUNT(date)) desc"},
		{"tag all in (\"a b\", c)", `{"type":"query","value":{"type":"allIn","key":"tag","value":[{"type":"text","value":"a b","col":13},{"type":"value","value":"c","col":20}],"col":1},"col":1}`, `tag all in ("a b", c)`},
		{"size>=10", `{"type":"query","value":{"type":"cmp","key":"size","op":">=","value":{"type":"value","value":"10","col":7},"col":1},"col":1}`, "size >= 10"},
		{"COUNT(face) != 2", `{"type":"query","value":{"type":"cmpFn","fn":"count","key":"face","op":"!=","value":{"type":"value","value":"2","col":16},"col":1},"col":1}`, "count(face) != 2"},
		{"exists(tag)", `{"type":"query","value":{"type":"existsFn","key":"tag","col":1},"col":1}`, "exists(tag)"},
		{"x in [a : z]", `{"type":"query","value":{"type":"inRange","key":"x","value":[{"type":"value","value":"a","col":7},{"type":"value","value":"z","col":11}],"col":1},"col":1}`, "x in [a : z]"},
		{"🌌 foo", `{"type":"query","value":{"type":"terms","value":[{"type":"value","value":"🌌","col":1},{"type":"value","value":"foo","col":4}],"col":1},"col":1}`, "terms(🌌, foo)"},
		{"\"a\nb\" c", "{\"type\":\"query\",\"value\":{\"type\":\"terms\",\"value\":[{\"type\":\"text\",\"value\":\"a\\nb\",\"col\":1},{\"type\":\"value\",\"value\":\"c\",\"col\":4}],\"col\":1},\"col\":1}", "terms(\"a\nb\", c)"},
		{"e\u0301", `{"type":"query","value":{"type":"value","value":"é","col":1},"col":1}`, "é"},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			t.Parallel()
			ast, err := Parse(test.input)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := marshalJSON(ast)
			if err != nil {
				t.Fatal(err)
			}
			if string(raw) != test.raw {
				t.Fatalf("raw AST mismatch\n got: %s\nwant: %s", raw, test.raw)
			}
			if got := StringifyAST(ast); got != test.text {
				t.Fatalf("string mismatch\n got: %q\nwant: %q", got, test.text)
			}
		})
	}
}

func TestAmbiguousSlashPreservesNearleyResultsAndLastChoice(t *testing.T) {
	t.Parallel()

	results, err := ParseAll("key:/foo://baz")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 {
		t.Fatalf("result count = %d, want 3", len(results))
	}
	for index, result := range results {
		raw, err := marshalJSON(result)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"type":"query","value":{"type":"keyValue","key":"key","value":{"type":"value","value":"/foo://baz","col":5},"col":1},"col":1}`
		if string(raw) != want {
			t.Fatalf("result %d mismatch: %s", index, raw)
		}
	}
	selected, err := Parse("key:/foo://baz")
	if err != nil {
		t.Fatal(err)
	}
	selectedRaw, _ := marshalJSON(selected)
	lastRaw, _ := marshalJSON(results[len(results)-1])
	if string(selectedRaw) != string(lastRaw) {
		t.Fatal("Parse did not select the last Earley result")
	}
}

func TestParseErrorMessagesMatchProductionHashes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		kind  ParseErrorKind
		size  int
		hash  string
	}{
		{"foo:", ParseErrorEmpty, 28, "ed3a0979dd0e13428ea3da7798ba65d93bab2096e48d403a2e8d318d398bc3ed"},
		{"foo and", ParseErrorEmpty, 31, "c8d0b5baf250de343f907e2892c8ad0a1c134870fe547a3822045d150bf93ed8"},
		{"order by", ParseErrorEmpty, 32, "de5f16868614a4935142cad7800f3e5574319782175d3b8b06a37c76cb2bc1e2"},
		{"count(foo)", ParseErrorEmpty, 34, "b38123d30973a3641eb77f5af6b9b2ee9e275e7f43e2ec92dd836b33dcec3109"},
		{"foo )", ParseErrorSyntax, 14267, "426a580cb4cec847b7d0f1a9a32508c4abb81e8694e3858cc966b6adf9fb0ce9"},
		{"foo: bar", ParseErrorSyntax, 2800, "08ebbc503e1ddf7dc73c507cb92cf258af340aa6a809389e8c26ce9d407ebe13"},
		{"foo all IN (bar)", ParseErrorSyntax, 491, "7ca337f744f6dcb082be61dbd0fe53d3569eae20cfe5ae4b5bc5490f668d54c7"},
		{"foo in ()", ParseErrorSyntax, 4020, "1277ee8d85069c044f09dbf2a98710bf4c6ec64e73cb6c492ce58480c950f97d"},
		{"foo in (bar,)", ParseErrorSyntax, 4405, "cf98a3f337a7ee23ab9d9a88d0920b5372dfa5373a5c4dc9ad5a5b04cb77ac49"},
		{"or ", ParseErrorSyntax, 7150, "4e556889fa4f4935de8078b08046c08442b7b8fd10bdc24c3309e6da7f9dfd3a"},
		{"foo\nbar", ParseErrorLexer, 5510, "8446263c67c50c30624fa1bc8f940e36dae65821353ece1730e9d3653bdd922e"},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			t.Parallel()
			_, err := Parse(test.input)
			parseError, ok := err.(*ParseError)
			if !ok {
				t.Fatalf("error = %T %v", err, err)
			}
			if parseError.Kind != test.kind {
				t.Fatalf("kind = %q, want %q", parseError.Kind, test.kind)
			}
			if utf16Length(parseError.Message) != test.size {
				t.Fatalf("message size = %d, want %d\n%s", utf16Length(parseError.Message), test.size, parseError.Message)
			}
			sum := sha256.Sum256([]byte(parseError.Message))
			if got := hex.EncodeToString(sum[:]); got != test.hash {
				t.Fatalf("message hash = %s, want %s\n%s", got, test.hash, parseError.Message)
			}
		})
	}
}

func TestEmptyParseReturnsSharedMutableSingleton(t *testing.T) {
	first, err := Parse("")
	if err != nil {
		t.Fatal(err)
	}
	second, err := Parse(" \t\n\ufeff")
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("empty queries did not return the shared singleton")
	}
	StringifyAST(first)
	if !second.HasData || !second.Value.(*Node).HasData {
		t.Fatal("shared singleton did not retain stringify mutation")
	}
}
