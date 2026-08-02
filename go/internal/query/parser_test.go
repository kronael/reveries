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

func TestToLowerRendersNonStrings(t *testing.T) {
	tests := []struct {
		value any
		want  string
	}{
		{value: "Hello", want: "hello"},
		{value: "ALREADY", want: "already"},
		{value: float64(42), want: "42"},
		{value: float64(-1), want: "-1"},
		{value: 1.5, want: "1.5"},
		{value: true, want: "true"},
		{value: nil, want: "null"},
		// Only the whole value is tested for being a string, so the elements
		// of a list keep their case.
		{value: []any{"a", "B"}, want: "a,B"},
		{value: []any{}, want: ""},
		{value: map[string]any{"a": float64(1)}, want: "[object Object]"},
	}

	for _, test := range tests {
		if got := ToLower(test.value); got != test.want {
			t.Errorf("ToLower(%v) = %q, want %q", test.value, got, test.want)
		}
	}
}

func TestDateFieldReadsIsoPositions(t *testing.T) {
	date := "2026-01-02T03:04:05.000Z"
	tests := []struct {
		key  string
		want float64
		ok   bool
	}{
		{key: "year", want: 2026, ok: true},
		{key: "month", want: 1, ok: true},
		{key: "day", want: 2, ok: true},
		{key: "hour", want: 3, ok: true},
		{key: "minute", want: 4, ok: true},
		{key: "second"},
	}

	for _, test := range tests {
		got, ok := DateField(date, test.key)
		if ok != test.ok {
			t.Errorf("DateField(%q) ok = %v, want %v", test.key, ok, test.ok)
			continue
		}
		if ok && got != test.want {
			t.Errorf("DateField(%q) = %v, want %v", test.key, got, test.want)
		}
	}

	// A date too short for the field yields an empty slice, which is zero.
	if got, _ := DateField("2026", "month"); got != 0 {
		t.Errorf("short date month = %v, want zero", got)
	}
}

func TestQueryTextPatterns(t *testing.T) {
	numbers := []string{"42", "0", "2026"}
	for _, value := range numbers {
		if !IsNumberText(value) {
			t.Errorf("%q is not a number", value)
		}
	}
	for _, value := range []string{"-1", "1.5", "abc", "", "1."} {
		if IsNumberText(value) {
			t.Errorf("%q read as a number", value)
		}
	}

	for _, value := range []string{"42", "-1", "1.5", "-1.5"} {
		if !IsFloatText(value) {
			t.Errorf("%q is not a float", value)
		}
	}
	for _, value := range []string{"1.", ".5", "abc", ""} {
		if IsFloatText(value) {
			t.Errorf("%q read as a float", value)
		}
	}

	for _, value := range []string{"2026", "2026-01", "2026-01-02"} {
		if !IsDateText(value) {
			t.Errorf("%q is not a date", value)
		}
	}
	for _, value := range []string{"2026-1-2", "20260102", "2026-01-02T03:04", ""} {
		if IsDateText(value) {
			t.Errorf("%q read as a date", value)
		}
	}
}

func TestPathHelpersSplitOnTheLastSeparator(t *testing.T) {
	tests := []struct {
		path     string
		basename string
		dirname  string
		ext      string
	}{
		{
			path: "photos/holiday/beach.jpg", basename: "beach.jpg",
			dirname: "photos/holiday", ext: "jpg",
		},
		{path: "beach.jpg", basename: "beach.jpg", dirname: "", ext: "jpg"},
		{path: "/beach.jpg", basename: "beach.jpg", dirname: "", ext: "jpg"},
		{path: "photos/", basename: "", dirname: "photos", ext: "photos/"},
		{path: "archive.tar.gz", basename: "archive.tar.gz", dirname: "", ext: "gz"},
		// A name with no dot reports itself, unlike the extractor helper.
		{path: "noextension", basename: "noextension", dirname: "", ext: "noextension"},
		{path: ".hidden", basename: ".hidden", dirname: "", ext: "hidden"},
	}

	for _, test := range tests {
		if got := Basename(test.path); got != test.basename {
			t.Errorf("Basename(%q) = %q, want %q", test.path, got, test.basename)
		}
		if got := Dirname(test.path); got != test.dirname {
			t.Errorf("Dirname(%q) = %q, want %q", test.path, got, test.dirname)
		}
		if got := Extension(test.path); got != test.ext {
			t.Errorf("Extension(%q) = %q, want %q", test.path, got, test.ext)
		}
	}
}

func TestExistsFilterTestsByKeyKind(t *testing.T) {
	tests := []struct {
		label string
		key   string
		entry map[string]any
		want  bool
	}{
		{label: "a set text", key: "make", entry: map[string]any{"make": "TestCam"}, want: true},
		{label: "an empty text", key: "make", entry: map[string]any{"make": ""}},
		{label: "a missing text", key: "make", entry: map[string]any{}},
		{label: "a null text", key: "country", entry: map[string]any{"country": nil}},
		{
			label: "a coordinate", key: "latitude",
			entry: map[string]any{"latitude": 48.1}, want: true,
		},
		// The origin counts as unset, so an entry there is not located.
		{label: "the origin", key: "latitude", entry: map[string]any{"latitude": float64(0)}},
		{
			label: "a coordinate written as text", key: "latitude",
			entry: map[string]any{"latitude": "48.1"},
		},
		{
			label: "a filled list", key: "tags",
			entry: map[string]any{"tags": []any{"holiday"}}, want: true,
		},
		{label: "an empty list", key: "tags", entry: map[string]any{"tags": []any{}}},
		{label: "a missing list", key: "faces", entry: map[string]any{}},
		// A key the query cannot test matches everything.
		{label: "an unknown key", key: "unknown", entry: map[string]any{}, want: true},
	}

	for _, test := range tests {
		if got := ExistsFilter(test.entry, test.key); got != test.want {
			t.Errorf("%s: ExistsFilter = %v, want %v", test.label, got, test.want)
		}
	}

	if ExistsFilterKindOf("unknown") != ExistsUnknown {
		t.Error("an unknown key was classified")
	}
	want := "Unknown exists mapping. key=unknown is unknown"
	if UnknownExistsMessage("unknown") != want {
		t.Errorf("message = %q", UnknownExistsMessage("unknown"))
	}
}

func TestInListFilterMatchesTagsWithoutCase(t *testing.T) {
	values := []string{"Holiday", "beach"}

	tests := []struct {
		label string
		entry map[string]any
		want  bool
	}{
		{label: "a matching tag", entry: map[string]any{"tags": []any{"holiday"}}, want: true},
		{label: "a differently cased tag", entry: map[string]any{"tags": []any{"BEACH"}}, want: true},
		{label: "an unrelated tag", entry: map[string]any{"tags": []any{"other"}}},
		{label: "no tags", entry: map[string]any{"tags": []any{}}},
		{label: "a missing field", entry: map[string]any{}},
		// A tags value that is not a list cannot be searched.
		{label: "a text field", entry: map[string]any{"tags": "holiday"}},
	}

	for _, test := range tests {
		if got := InListFilter(test.entry, "tags", values); got != test.want {
			t.Errorf("%s: InListFilter = %v, want %v", test.label, got, test.want)
		}
	}

	// Only tags can be queried this way; any other key matches everything.
	if !InListFilter(map[string]any{}, "faces", values) {
		t.Error("an unusable key did not match everything")
	}
	want := "Unknown inList compare mapping. key=faces is unknown"
	if UnknownInListMessage("faces") != want {
		t.Errorf("message = %q", UnknownInListMessage("faces"))
	}
}

func TestOrderScoreReadsTheKey(t *testing.T) {
	entry := map[string]any{
		"width": float64(300), "height": float64(20), "duration": float64(5),
		"updated": float64(1), "date": "2026-01-01",
		"files": []any{map[string]any{"size": float64(30)}},
	}

	tests := []struct {
		key       string
		want      float64
		direction OrderDirection
		known     bool
	}{
		{key: "width", want: 300, direction: OrderDescending, known: true},
		{key: "height", want: 20, direction: OrderDescending, known: true},
		{key: "duration", want: 5, direction: OrderDescending, known: true},
		{key: "updated", want: 1, direction: OrderDescending, known: true},
		// The size of the first file stands for the whole entry.
		{key: "filesize", want: 30, direction: OrderDescending, known: true},
		// A key that cannot be read scores every entry the same.
		{key: "unknown", want: 1, direction: OrderAscending},
	}

	for _, test := range tests {
		score, direction, known := OrderScore(entry, test.key)
		if score != test.want || direction != test.direction || known != test.known {
			t.Errorf("OrderScore(%q) = %v/%v/%v, want %v/%v/%v",
				test.key, score, direction, known,
				test.want, test.direction, test.known)
		}
	}

	empty := map[string]any{"files": []any{}}
	if score, _, _ := OrderScore(empty, "filesize"); score != 0 {
		t.Errorf("an entry without files scored %v", score)
	}
}

func TestOrderCountScoreCountsLists(t *testing.T) {
	entry := map[string]any{
		"files": []any{"a", "b"},
		"tags":  []any{"x"},
	}

	for key, want := range map[string]float64{"files": 2, "tags": 1, "faces": 0} {
		score, direction, known := OrderCountScore(entry, key)
		if score != want || direction != OrderDescending || !known {
			t.Errorf("OrderCountScore(%q) = %v/%v/%v, want %v", key, score, direction, known, want)
		}
	}

	score, direction, known := OrderCountScore(entry, "unknown")
	if score != 1 || direction != OrderAscending || known {
		t.Errorf("unknown count = %v/%v/%v", score, direction, known)
	}
}

func TestSortEntriesFallsBackToTheDate(t *testing.T) {
	entries := []any{
		map[string]any{"id": "a", "score": float64(1), "date": "2026-01-03"},
		map[string]any{"id": "b", "score": float64(2), "date": "2026-01-02"},
		map[string]any{"id": "c", "score": float64(1), "date": "2026-01-01"},
		map[string]any{"id": "d", "score": float64(0), "date": "2026-01-04"},
	}
	score := func(entry any) float64 {
		value, _ := entry.(map[string]any)["score"].(float64)
		return value
	}
	date := func(entry any) string {
		value, _ := entry.(map[string]any)["date"].(string)
		return value
	}
	ids := func(sorted []any) []string {
		names := []string{}
		for _, entry := range sorted {
			name, _ := entry.(map[string]any)["id"].(string)
			names = append(names, name)
		}
		return names
	}

	descending := ids(SortEntries(entries, score, date, OrderDescending))
	// The highest score first, then the tie broken by date, then the entry
	// without a score.
	if descending[0] != "b" || descending[len(descending)-1] != "d" {
		t.Errorf("descending = %v", descending)
	}

	ascending := ids(SortEntries(entries, score, date, OrderAscending))
	if ascending[len(ascending)-1] != "b" {
		t.Errorf("ascending = %v", ascending)
	}

	// The input is left alone.
	if entries[0].(map[string]any)["id"] != "a" {
		t.Error("the original order was changed")
	}
}

func TestParseDurationReadsEveryForm(t *testing.T) {
	tests := []struct {
		value string
		want  float64
		ok    bool
	}{
		{value: "5", want: 5, ok: true},
		{value: "90", want: 90, ok: true},
		{value: "1:30", want: 90, ok: true},
		{value: "01:30", want: 90, ok: true},
		{value: "1:00:00", want: 3600, ok: true},
		{value: "10:00:00", want: 36000, ok: true},
		{value: "abc"},
		{value: ""},
		{value: "1:2:3:4"},
	}

	for _, test := range tests {
		got, ok := ParseDuration(test.value)
		if ok != test.ok {
			t.Errorf("ParseDuration(%q) ok = %v, want %v", test.value, ok, test.ok)
			continue
		}
		if ok && got != test.want {
			t.Errorf("ParseDuration(%q) = %v, want %v", test.value, got, test.want)
		}
	}
}

func TestParseRatioReadsNumbersAndFractions(t *testing.T) {
	tests := []struct {
		value string
		want  float64
		ok    bool
	}{
		{value: "1.5", want: 1.5, ok: true},
		{value: "2", want: 2, ok: true},
		{value: "16/9", want: 16.0 / 9.0, ok: true},
		{value: "4/3", want: 4.0 / 3.0, ok: true},
		{value: "1/1", want: 1, ok: true},
		{value: "abc"},
		{value: ""},
		// A fraction may not start from zero.
		{value: "0/1"},
	}

	for _, test := range tests {
		got, ok := ParseRatio(test.value)
		if ok != test.ok {
			t.Errorf("ParseRatio(%q) ok = %v, want %v", test.value, ok, test.ok)
			continue
		}
		if ok && got != test.want {
			t.Errorf("ParseRatio(%q) = %v, want %v", test.value, got, test.want)
		}
	}
}

func TestParseBytesMultipliesByPowersOfTwo(t *testing.T) {
	tests := []struct {
		value string
		want  float64
		ok    bool
	}{
		{value: "1024", want: 1024, ok: true},
		// A suffix is a power of two, not a power of ten.
		{value: "1k", want: 1024, ok: true},
		{value: "1K", want: 1024, ok: true},
		{value: "1kb", want: 1024, ok: true},
		{value: "1M", want: 1048576, ok: true},
		{value: "2g", want: 2147483648, ok: true},
		{value: "1t", want: 1099511627776, ok: true},
		{value: "abc"},
		{value: ""},
		{value: "1x"},
	}

	for _, test := range tests {
		got, ok := ParseBytes(test.value)
		if ok != test.ok {
			t.Errorf("ParseBytes(%q) ok = %v, want %v", test.value, ok, test.ok)
			continue
		}
		if ok && got != test.want {
			t.Errorf("ParseBytes(%q) = %v, want %v", test.value, got, test.want)
		}
	}
}

func TestCompareAppliesTheOperator(t *testing.T) {
	if !CompareNumbers(1, "<", 2) || CompareNumbers(2, "<", 1) {
		t.Error("less than is wrong")
	}
	if !CompareNumbers(2, ">=", 2) || !CompareNumbers(1, "!=", 2) {
		t.Error("comparison is wrong")
	}
	// An unknown operator matches nothing, and the loose one does not apply
	// to a number. See BUGS.md RV24.
	if CompareNumbers(1, "?", 1) || CompareNumbers(1, "~", 1) {
		t.Error("an unusable operator matched")
	}

	if !CompareText("abc", "~", "b") || CompareText("abc", "~", "z") {
		t.Error("the loose text comparison is wrong")
	}
}

func TestCompareTextListMatchesAnyValue(t *testing.T) {
	values := []string{"a", "b"}

	if !CompareTextList(values, "=", "a", true) {
		t.Error("a present value did not match")
	}
	if CompareTextList(values, "=", "c", true) {
		t.Error("an absent value matched")
	}
	if !CompareTextList(values, "!=", "c", true) {
		t.Error("the negated operator did not match")
	}
	if CompareTextList(values, "!=", "a", true) {
		t.Error("the negated operator matched a present value")
	}
	if !CompareTextList([]string{"abc"}, "~", "B", true) {
		t.Error("the loose comparison ignores case on both sides")
	}

	// An entry without the list matches only the negated operator.
	if !CompareTextList(nil, "!=", "a", false) {
		t.Error("a missing list did not match the negated operator")
	}
	if CompareTextList(nil, "=", "a", false) {
		t.Error("a missing list matched an equality")
	}
}

func TestCompareKindOfDispatchesByKeyOperatorAndValue(t *testing.T) {
	tests := []struct {
		key   string
		op    string
		value string
		want  CompareKind
	}{
		{key: "id", op: "=", value: "abcde", want: CompareIDPrefix},
		{key: "id", op: "!=", value: "abcde", want: CompareIDNotPrefix},
		{key: "id", op: "~", value: "abcde", want: CompareIDContains},
		{key: "make", op: "=", value: "x", want: CompareLowerText},
		{key: "type", op: "=", value: "image", want: CompareExactText},
		// The type must name one the gallery knows.
		{key: "type", op: "=", value: "bogus", want: CompareUnsupported},
		{key: "filesize", op: ">", value: "1k", want: CompareFileSize},
		{key: "year", op: "=", value: "2026", want: CompareDateField},
		{key: "date", op: "=", value: "2026-01-02", want: CompareDate},
		{key: "width", op: ">", value: "100", want: CompareNumericField},
		// A width has to be written as a whole number.
		{key: "width", op: ">", value: "abc", want: CompareUnsupported},
		{key: "ratio", op: "=", value: "16/9", want: CompareRatio},
		{key: "duration", op: "=", value: "1:30", want: CompareDuration},
		{key: "latitude", op: ">", value: "-48.1", want: CompareNumericField},
		{key: "tag", op: "=", value: "x", want: CompareTag},
		{key: "object", op: "=", value: "x", want: CompareObject},
		{key: "unknown", op: "=", value: "x", want: CompareUnsupported},
		{key: "type", op: "<", value: "image", want: CompareUnsupported},
	}

	for _, test := range tests {
		got := CompareKindOf(test.key, test.op, test.value)
		if got != test.want {
			t.Errorf("CompareKindOf(%q, %q, %q) = %v, want %v",
				test.key, test.op, test.value, got, test.want)
		}
	}
}

func TestCompareEntryReadsTheEntry(t *testing.T) {
	entry := map[string]any{
		"id": "abcdef0123456789", "type": "image", "make": "TestCam",
		"date": "2026-01-02T03:04:05.000Z", "width": float64(1920),
		"height": float64(1080), "duration": float64(0),
		"files": []any{map[string]any{
			"index": "files", "filename": "holiday/beach.jpg", "size": float64(2048),
		}},
		"tags":    []any{"Holiday"},
		"objects": []any{map[string]any{"class": "Dog"}},
	}

	tests := []struct {
		label string
		key   string
		op    string
		value string
		want  bool
	}{
		{label: "an id prefix", key: "id", op: "=", value: "abcde", want: true},
		// A short id never matches, so a stray word cannot select everything.
		{label: "a short id", key: "id", op: "=", value: "abc"},
		{label: "a camera", key: "make", op: "=", value: "testcam", want: true},
		{label: "a loose camera", key: "make", op: "~", value: "cam", want: true},
		{label: "a type", key: "type", op: "=", value: "image", want: true},
		{label: "a file index", key: "index", op: "=", value: "files", want: true},
		{label: "a path", key: "path", op: "=", value: "holiday", want: true},
		{label: "a basename", key: "filename", op: "=", value: "beach.jpg", want: true},
		{label: "an extension", key: "ext", op: "=", value: "jpg", want: true},
		{label: "a size above", key: "filesize", op: ">", value: "1k", want: true},
		{label: "a year", key: "year", op: "=", value: "2026", want: true},
		{label: "a month", key: "month", op: "=", value: "1", want: true},
		{label: "a date", key: "date", op: "=", value: "2026-01-02", want: true},
		{label: "a width", key: "width", op: ">", value: "1000", want: true},
		{label: "a ratio", key: "ratio", op: "=", value: "16/9", want: true},
		{label: "a tag", key: "tag", op: "=", value: "holiday", want: true},
		{label: "an object", key: "object", op: "=", value: "dog", want: true},
		{label: "a missing object", key: "object", op: "=", value: "cat"},
		// An unusable comparison matches everything.
		{label: "an unknown key", key: "unknown", op: "=", value: "x", want: true},
	}

	for _, test := range tests {
		if got := CompareEntry(entry, test.key, test.op, test.value); got != test.want {
			t.Errorf("%s: CompareEntry = %v, want %v", test.label, got, test.want)
		}
	}
}

func TestCompareEntryHandlesEntriesWithoutFiles(t *testing.T) {
	entry := map[string]any{"id": "no-files", "type": "image", "date": "2024-01-01T00:00:00.000Z"}

	// An entry without files matches only the negated operator.
	if CompareEntry(entry, "ext", "=", "jpg") {
		t.Error("an entry without files matched an equality")
	}
	if !CompareEntry(entry, "ext", "!=", "jpg") {
		t.Error("an entry without files did not match the negated operator")
	}
	// A missing numeric field never matches.
	if CompareEntry(entry, "width", ">", "100") {
		t.Error("an entry without a width matched")
	}
	if CompareEntry(entry, "ratio", ">", "1") {
		t.Error("an entry without dimensions matched a ratio")
	}
}
