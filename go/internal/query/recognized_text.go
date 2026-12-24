package query

import (
	"strings"
	"unicode"
)

var baseLetters = baseLettersOf(map[rune]string{
	'a': "àáâãäåāăąǎǟǡǻȁȃȧ",
	'c': "çćĉċč",
	'd': "ďđ",
	'e': "èéêëēĕėęěȅȇȩ",
	'g': "ĝğġģǧǵ",
	'h': "ĥȟ",
	'i': "ìíîïĩīĭįǐȉȋ",
	'j': "ĵǰ",
	'k': "ķǩ",
	'l': "ĺļľł",
	'n': "ñńņňǹ",
	'o': "òóôõöōŏőơǒǫǭȍȏȫȭȯȱø",
	'r': "ŕŗřȑȓ",
	's': "śŝşšș",
	't': "ţťțŧ",
	'u': "ùúûüũūŭůűųưǔǖǘǚǜȕȗ",
	'w': "ŵ",
	'y': "ýÿŷȳ",
	'z': "źżž",
})

func baseLettersOf(accented map[rune]string) map[rune]rune {
	letters := map[rune]rune{}
	for base, variants := range accented {
		for _, variant := range variants {
			letters[variant] = base
		}
	}
	return letters
}

// FoldText lowercases text and drops its diacritics, so that a name typed
// without them is found.
func FoldText(text string) string {
	return strings.Map(func(char rune) rune {
		if unicode.Is(unicode.Mn, char) {
			return -1
		}
		char = unicode.ToLower(char)
		if base, found := baseLetters[char]; found {
			return base
		}
		return char
	}, text)
}

// TextWords splits folded text into its words.
func TextWords(text string) []string {
	return strings.FieldsFunc(FoldText(text), func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsDigit(char)
	})
}

func foldPhrase(text string) string {
	words := TextWords(text)
	if len(words) == 0 {
		return ""
	}
	return " " + strings.Join(words, " ")
}

func recognizedText(entry map[string]any) string {
	plugin, _ := entry["plugin"].(map[string]any)
	vision, _ := plugin["inferenceVision"].(map[string]any)
	text, _ := vision["text"].(map[string]any)
	data, _ := text["data"].(string)
	return foldPhrase(data)
}

func compareRecognizedText(text, op, right string) bool {
	found := right != "" && strings.Contains(text, right)
	return found == (op != "!=")
}

// RecognizedText is the folded text a prepared entry's picture shows, each word
// after a space.
func (entry *Entry) RecognizedText() string {
	if entry.metadata != nil {
		return entry.metadata.text
	}
	return recognizedText(entry.Fields)
}
