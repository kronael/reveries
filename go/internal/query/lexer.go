package query

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type Token struct {
	Type       string `json:"type"`
	Value      string `json:"value"`
	Text       string `json:"text"`
	Offset     int    `json:"offset"`
	LineBreaks int    `json:"lineBreaks"`
	Line       int    `json:"line"`
	Col        int    `json:"col"`
}

func (token *Token) String() string {
	return token.Value
}

type lexerError struct {
	message string
}

func (err *lexerError) Error() string {
	return err.message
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

func (lexer *lexer) next() (*Token, error) {
	if lexer.index == len(lexer.buffer) {
		return nil, nil
	}
	start := lexer.index
	tokenType, end, value := lexer.match()
	if tokenType == "" {
		end = len(lexer.buffer)
		text := lexer.buffer[start:end]
		token := lexer.makeToken("", text, text, start)
		lexer.advance(text)
		return nil, &lexerError{message: lexer.formatError(token, "invalid syntax")}
	}
	text := lexer.buffer[start:end]
	token := lexer.makeToken(tokenType, value, text, start)
	lexer.advance(text)
	return token, nil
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

func (lexer *lexer) makeToken(tokenType, value, text string, _ int) *Token {
	return &Token{
		Type:       tokenType,
		Value:      value,
		Text:       text,
		Offset:     lexer.offset,
		LineBreaks: strings.Count(text, "\n"),
		Line:       lexer.line,
		Col:        lexer.col,
	}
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

func (lexer *lexer) formatError(token *Token, message string) string {
	displayedLines := lastNLines(lexer.buffer, lexer.line-token.Line+3)
	firstDisplayedLine := max(token.Line-2, 1)
	lastDisplayedLine := token.Line + 2
	lastLineDigits := len(fmt.Sprint(lastDisplayedLine))
	lines := []string{fmt.Sprintf("%s at line %d col %d:", message, token.Line, token.Col), ""}
	for index, line := range displayedLines {
		lineNumber := firstDisplayedLine + index
		lines = append(lines, leftPad(fmt.Sprint(lineNumber), lastLineDigits)+"  "+line)
		if lineNumber == token.Line {
			lines = append(lines, leftPad("", lastLineDigits+token.Col+1)+"^")
		}
	}
	return strings.Join(lines, "\n")
}

func formatTokenError(buffer string, token *Token, message string) string {
	lexer := newLexer(buffer)
	lexer.line = token.Line + token.LineBreaks
	lexer.col = token.Col + utf16Length(token.Text)
	if token.LineBreaks != 0 {
		lastBreak := strings.LastIndex(token.Text, "\n")
		lexer.col = utf16Length(token.Text[lastBreak+1:]) + 1
	}
	return lexer.formatError(token, message)
}

func lastNLines(text string, count int) []string {
	position := len(text)
	lineBreaks := 0
	for {
		index := strings.LastIndex(text[:position], "\n")
		if index == -1 {
			break
		}
		lineBreaks++
		position = index
		if lineBreaks == count || position == 0 {
			break
		}
	}
	if lineBreaks < count {
		position = 0
	} else {
		position++
	}
	return strings.Split(text[position:], "\n")
}

func leftPad(value string, length int) string {
	if len(value) > length {
		return value
	}
	return strings.Repeat(" ", length-len(value)) + value
}

func jsonString(value string) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}
