package query

import (
	"encoding/json"
	"testing"
)

func TestTextFindsPhotosByTheirRecognizedText(t *testing.T) {
	raw := func(plugin string) *Entry {
		entry, err := DecodeEntry(json.RawMessage(`{"id":"abcdef","plugin":` + plugin + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return entry
	}
	sign := raw(`{"inferenceVision":{"text":{"data":"PRAHA HLAVNÍ\nNÁDRAŽÍ!\n1 234,50 Kč"}}}`)
	bare := raw(`{}`)
	for text, want := range map[string]bool{
		`text:"Praha hlavní nádraží"`: true,
		`text:"hlavni nadr"`:          true,
		`text:NÁDRAŽÍ`:                true,
		"text:na\u0301draz\u030ci":    true,
		`text ~ nadrazi`:              true,
		`text = "1 234,50"`:           true,
		`text:draží`:                  false,
		`text:brno`:                   false,
		`text:"!"`:                    false,
		`text != brno`:                true,
		`text != praha`:               false,
	} {
		for name, entry := range map[string]*Entry{"decoded": sign, "prepared": PrepareEntry(sign)} {
			if got := matchesQuery(t, text, entry); got != want {
				t.Errorf("%s: %s = %t, want %t", name, text, got, want)
			}
		}
	}
	if matchesQuery(t, `text:praha`, bare) || !matchesQuery(t, `text != praha`, PrepareEntry(bare)) {
		t.Error("an entry without text must match only !=")
	}
}

func matchesQuery(t *testing.T, text string, entry *Entry) bool {
	t.Helper()
	parsed, err := Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	context := &Context{HandleError: func(node *Node, _ *Context, message string) (bool, error) {
		t.Fatalf("%s is unknown: %s", text, message)
		return false, nil
	}}
	node := TransformAST(parsed, context, TransformRules, SimplifyRules)
	if err := Assemble(node, context); err != nil {
		t.Fatal(err)
	}
	matched, err := node.Filter(entry)
	if err != nil {
		t.Fatal(err)
	}
	return matched
}
