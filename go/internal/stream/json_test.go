package stream

import (
	"errors"
	"reflect"
	"testing"
)

type JSONMetadata struct {
	ID     string   `json:"id"`
	Labels []string `json:"labels"`
}

func TestParseJSONBuffersChunksAndDecodesTypedMetadata(t *testing.T) {
	t.Parallel()

	stage := ParseJSON[JSONMetadata]()
	chunks := [][]byte{
		[]byte(`{"id":"media","labels":["caf`),
		{0xc3},
		append([]byte{0xa9}, []byte(`"]}`)...),
	}
	for _, chunk := range chunks {
		if err := stage.Write(chunk, func(JSONMetadata) error {
			t.Fatal("JSON emitted before flush")
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	var actual JSONMetadata
	if err := stage.Flush(func(value JSONMetadata) error {
		actual = value
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	expected := JSONMetadata{ID: "media", Labels: []string{"café"}}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("metadata = %#v, want %#v", actual, expected)
	}
}

func TestParseJSONReadsBufferedBytesAtFlush(t *testing.T) {
	t.Parallel()

	chunk := []byte("falsx")
	stage := ParseJSON[bool]()
	if err := stage.Write(chunk, func(bool) error { return nil }); err != nil {
		t.Fatal(err)
	}
	chunk[len(chunk)-1] = 'e'
	actual := true
	if err := stage.Flush(func(value bool) error {
		actual = value
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if actual {
		t.Fatal("parser copied a chunk before flush")
	}
}

func TestParseJSONMatchesBufferUTF8Replacement(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		input    []byte
		expected string
	}{
		{name: "invalid leaders", input: []byte{0x22, 0x80, 0x80, 0x22}, expected: "��"},
		{name: "truncated sequence", input: []byte{0x22, 0xe2, 0x82, 0x22}, expected: "�"},
		{name: "bad continuation", input: []byte{0x22, 0xe2, 0x28, 0xa1, 0x22}, expected: "�(�"},
	}
	for _, testCase := range cases {
		stage := ParseJSON[string]()
		if err := stage.Write(testCase.input, func(string) error { return nil }); err != nil {
			t.Fatal(err)
		}
		actual := ""
		if err := stage.Flush(func(value string) error {
			actual = value
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if actual != testCase.expected {
			t.Errorf("%s = %q, want %q", testCase.name, actual, testCase.expected)
		}
	}
}

func TestParseJSONNullAndErrorsAreLoud(t *testing.T) {
	t.Parallel()

	nullStage := ParseJSON[any]()
	if err := nullStage.Write([]byte(" \nnull\t"), func(any) error {
		t.Fatal("null emitted a value")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := nullStage.Flush(func(any) error {
		t.Fatal("null emitted a value")
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	for _, input := range [][]byte{nil, []byte("{")} {
		stage := ParseJSON[any]()
		if err := stage.Write(input, func(any) error { return nil }); err != nil {
			t.Fatal(err)
		}
		err := stage.Flush(func(any) error {
			t.Fatal("malformed JSON emitted a value")
			return nil
		})
		var parseError *ParseJSONError
		if !errors.As(err, &parseError) {
			t.Errorf("parse error = %v", err)
		} else if len(err.Error()) < len("Could not parse JSON:") ||
			err.Error()[:len("Could not parse JSON:")] != "Could not parse JSON:" {
			t.Errorf("parse error prefix = %q", err)
		}
	}

	wantError := errors.New("downstream failed")
	emitStage := ParseJSON[bool]()
	if err := emitStage.Write([]byte("true"), func(bool) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := emitStage.Flush(func(bool) error { return wantError }); !errors.Is(err, wantError) {
		t.Fatalf("emit error = %v", err)
	}
}
