package query

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type token struct {
	kind   string
	value  string
	text   string
	offset int
	line   int
	col    int
}

type lexer struct {
	buffer string
	index  int
	offset int
	line   int
	col    int
}

var keywordTypes = map[string]string{
	"or": "or", "OR": "OR",
	"and": "and", "AND": "AND",
	"not": "not", "NOT": "NOT",
	"all": "all", "ALL": "ALL",
	"in": "inOp", "IN": "IN",
	"order": "order", "ORDER": "ORDER",
	"by": "by", "BY": "BY",
	"asc": "asc", "ASC": "ASC",
	"desc": "desc", "DESC": "DESC",
	"count": "count", "COUNT": "COUNT",
	"exists": "exists", "EXISTS": "EXISTS",
}

func newLexer(text string) *lexer {
	return &lexer{buffer: text, line: 1, col: 1}
}

// next reads a token, or nil at the end of the text. Text that is no token
// comes as one "bad" token of its first rune, which no rule of the grammar
// takes, so the parser reports it only when nothing before it is wrong.
func (lexer *lexer) next() *token {
	if lexer.index == len(lexer.buffer) {
		return nil
	}
	start := lexer.index
	tokenType, end, value := lexer.match()
	if tokenType == "" {
		_, size := firstRune(lexer.buffer[start:])
		text := lexer.buffer[start : start+size]
		bad := lexer.makeToken("bad", text, text)
		lexer.index = len(lexer.buffer)
		return bad
	}
	text := lexer.buffer[start:end]
	read := lexer.makeToken(tokenType, value, text)
	lexer.advance(text)
	return read
}

// HasLoneQuote says whether a word of text starts with a quote that nothing
// closes. It would pair with a quote written after the text.
func HasLoneQuote(text string) bool {
	lexer := newLexer(text)
	for next := lexer.next(); next != nil; next = lexer.next() {
		if next.kind == "value" && (next.value[0] == '"' || next.value[0] == '\'') {
			return true
		}
	}
	return false
}

func (lexer *lexer) match() (string, int, string) {
	start := lexer.index
	remaining := lexer.buffer[start:]
	if strings.HasPrefix(remaining, " ") || strings.HasPrefix(remaining, "\t") {
		end := start
		for end < len(lexer.buffer) && (lexer.buffer[end] == ' ' || lexer.buffer[end] == '\t') {
			end++
		}
		return "ws", end, lexer.buffer[start:end]
	}

	literals := []struct {
		text      string
		tokenType string
	}{
		{"(", "lparen"}, {")", "rparen"}, {"[", "lbracket"}, {"]", "rbracket"},
		{":", "colon"}, {",", "comma"}, {"<=", "le"}, {">=", "ge"},
		{"!=", "ne"}, {">", "gt"}, {"<", "lt"}, {"=", "eq"}, {"~", "tilde"},
		{"/", "slash"},
	}
	for _, literal := range literals {
		if strings.HasPrefix(remaining, literal.text) {
			return literal.tokenType, start + len(literal.text), literal.text
		}
	}

	if quote, size := firstRune(remaining); quote == '\'' || quote == '"' {
		if end, ok := matchQuoted(lexer.buffer, start, quote, size); ok {
			text := lexer.buffer[start:end]
			value := text[size : len(text)-size]
			return "text", end, strings.ReplaceAll(value, `\`+string(quote), string(quote))
		}
	}

	if end, ok := matchHex(lexer.buffer, start); ok {
		return "value", end, lexer.buffer[start:end]
	}

	if current, size := firstRune(remaining); isIdentifierRune(current) {
		end := start + size
		for end < len(lexer.buffer) {
			next, nextSize := firstRune(lexer.buffer[end:])
			if !isIdentifierRune(next) {
				break
			}
			end += nextSize
		}
		value := lexer.buffer[start:end]
		if tokenType, ok := keywordTypes[value]; ok {
			return tokenType, end, value
		}
		return "identifier", end, value
	}

	end := start
	for end < len(lexer.buffer) {
		current, size := firstRune(lexer.buffer[end:])
		if isValueDelimiter(current) {
			break
		}
		end += size
	}
	if end > start {
		return "value", end, lexer.buffer[start:end]
	}
	return "", start, ""
}

func matchQuoted(text string, start int, quote rune, quoteSize int) (int, bool) {
	for index := start + quoteSize; index < len(text); {
		current, size := firstRune(text[index:])
		if current == quote {
			return index + size, true
		}
		if current == '\\' {
			nextIndex := index + size
			if nextIndex >= len(text) {
				return 0, false
			}
			next, nextSize := firstRune(text[nextIndex:])
			if next != quote && next != '\\' && next != 'r' && next != 'n' {
				return 0, false
			}
			index = nextIndex + nextSize
			continue
		}
		index += size
	}
	return 0, false
}

func matchHex(text string, start int) (int, bool) {
	end := start
	digit := false
	for end < len(text) && strings.IndexByte("0123456789abcdef", text[end]) >= 0 {
		digit = digit || text[end] <= '9'
		end++
	}
	delimited := end == len(text) || isValueDelimiter(rune(text[end]))
	return end, digit && delimited
}

func firstRune(text string) (rune, int) {
	if text == "" {
		return 0, 0
	}
	return utf8.DecodeRuneInString(text)
}

func isIdentifierRune(value rune) bool {
	return value == '.' || value >= 'A' && value <= 'Z' ||
		value >= 'a' && value <= 'z' || value >= '\u00c0' && value <= '\u017f'
}

func isValueDelimiter(value rune) bool {
	return strings.ContainsRune(" \t\n\r:=<>!()[],", value)
}

func (lexer *lexer) makeToken(kind, value, text string) *token {
	return &token{kind: kind, value: value, text: text,
		offset: lexer.offset, line: lexer.line, col: lexer.col}
}

func (lexer *lexer) advance(text string) {
	lexer.index += len(text)
	units := utf16Length(text)
	lexer.offset += units
	lineBreaks := strings.Count(text, "\n")
	lexer.line += lineBreaks
	if lineBreaks == 0 {
		lexer.col += units
		return
	}
	lastBreak := strings.LastIndex(text, "\n")
	lexer.col = utf16Length(text[lastBreak+1:]) + 1
}

func utf16Length(text string) int {
	return len(utf16.Encode([]rune(text)))
}
