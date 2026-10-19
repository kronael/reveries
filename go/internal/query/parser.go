package query

import (
	"fmt"
	"strings"
	"unicode"
)

type ParseErrorKind string

const (
	ParseErrorSyntax ParseErrorKind = "syntax"
	ParseErrorLexer  ParseErrorKind = "lexer"
	ParseErrorEmpty  ParseErrorKind = "empty-results"
	ParseErrorLimit  ParseErrorKind = "too-complex"
)

const maxParseStates = 50_000

type ParseError struct {
	Kind      ParseErrorKind
	Message   string
	Offset    int
	HasOffset bool
	Token     *Token
}

func (err *ParseError) Error() string {
	return err.Message
}

var emptyQuery = &Node{
	Type: "query",
	Value: &Node{
		Type: "noop",
		Col:  0,
	},
	HasValue: true,
	Col:      0,
}

func Parse(text string) (*Node, error) {
	results, err := ParseAll(text)
	if err != nil {
		return nil, err
	}
	return results[len(results)-1], nil
}

func ParseAll(text string) ([]*Node, error) {
	if javascriptTrimmedEmpty(text) {
		return []*Node{emptyQuery}, nil
	}
	parser := newEarleyParser(queryGrammar(), text)
	results, err := parser.feed()
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, &ParseError{
			Kind:    ParseErrorEmpty,
			Message: "Empty results for query " + text,
		}
	}
	nodes := make([]*Node, len(results))
	for index, result := range results {
		nodes[index] = result.(*Node)
	}
	return nodes, nil
}

func javascriptTrimmedEmpty(text string) bool {
	return len(strings.TrimFunc(text, func(value rune) bool {
		return unicode.IsSpace(value) || value == '\ufeff'
	})) == 0
}

type symbol struct {
	name     string
	terminal bool
}

func nonterminal(name string) symbol {
	return symbol{name: name}
}

func terminal(name string) symbol {
	return symbol{name: name, terminal: true}
}

type postprocess func([]any, int) any

type rule struct {
	name        string
	symbols     []symbol
	postprocess postprocess
}

func (rule *rule) display(cursor int) string {
	left := make([]string, cursor)
	for index := 0; index < cursor; index++ {
		left[index] = rule.symbols[index].shortDisplay()
	}
	right := make([]string, len(rule.symbols)-cursor)
	for index := cursor; index < len(rule.symbols); index++ {
		right[index-cursor] = rule.symbols[index].shortDisplay()
	}
	return rule.name + " → " + strings.Join(left, " ") + " ● " + strings.Join(right, " ")
}

func (symbol symbol) shortDisplay() string {
	if symbol.terminal {
		return "%" + symbol.name
	}
	return symbol.name
}

type grammar struct {
	rules  []*rule
	start  string
	byName map[string][]*rule
}

func newGrammar(rules []*rule, start string) *grammar {
	grammar := &grammar{rules: rules, start: start, byName: map[string][]*rule{}}
	for _, rule := range rules {
		grammar.byName[rule.name] = append(grammar.byName[rule.name], rule)
	}
	return grammar
}

type wantedStates struct {
	states []*state
}

type state struct {
	rule      *rule
	dot       int
	reference int
	wantedBy  *wantedStates
	complete  bool
	data      any
	children  []any
}

func newState(rule *rule, dot, reference int, wantedBy *wantedStates) *state {
	return &state{
		rule: rule, dot: dot, reference: reference, wantedBy: wantedBy,
		complete: dot == len(rule.symbols), data: []any{},
	}
}

func (state *state) nextState(child any) *state {
	next := newState(state.rule, state.dot+1, state.reference, state.wantedBy)
	next.children = make([]any, len(state.children)+1)
	copy(next.children, state.children)
	next.children[len(state.children)] = child
	if next.complete {
		next.data = next.children
	}
	return next
}

func (state *state) finish() {
	if state.rule.postprocess != nil {
		state.data = state.rule.postprocess(state.data.([]any), state.reference)
	}
}

type column struct {
	grammar   *grammar
	index     int
	states    []*state
	wants     map[string]*wantedStates
	scannable []*state
	completed map[string][]*state
}

func newColumn(grammar *grammar, index int) *column {
	return &column{
		grammar: grammar, index: index, wants: map[string]*wantedStates{},
		completed: map[string][]*state{},
	}
}

func (column *column) process(budget int) bool {
	for index := 0; index < len(column.states); index++ {
		if len(column.states) > budget {
			return false
		}
		current := column.states[index]
		if current.complete {
			current.finish()
			for wantedIndex := len(current.wantedBy.states) - 1; wantedIndex >= 0; wantedIndex-- {
				column.complete(current.wantedBy.states[wantedIndex], current)
			}
			if current.reference == column.index {
				column.completed[current.rule.name] = append(column.completed[current.rule.name], current)
			}
			continue
		}

		expected := current.rule.symbols[current.dot]
		if expected.terminal {
			column.scannable = append(column.scannable, current)
			continue
		}
		wanted, ok := column.wants[expected.name]
		if ok {
			wanted.states = append(wanted.states, current)
			for _, nullable := range column.completed[expected.name] {
				column.complete(current, nullable)
			}
			continue
		}
		wanted = &wantedStates{states: []*state{current}}
		column.wants[expected.name] = wanted
		column.predict(expected.name, wanted)
	}
	return true
}

func (column *column) predict(name string, wantedBy *wantedStates) {
	for _, rule := range column.grammar.byName[name] {
		column.states = append(column.states, newState(rule, 0, column.index, wantedBy))
	}
}

func (column *column) complete(left, right *state) {
	column.states = append(column.states, left.nextState(right.data))
}

type earleyParser struct {
	grammar *grammar
	text    string
	lexer   *lexer
	table   []*column
	current int
	states  int
}

func newEarleyParser(grammar *grammar, text string) *earleyParser {
	first := newColumn(grammar, 0)
	first.wants[grammar.start] = &wantedStates{}
	first.predict(grammar.start, first.wants[grammar.start])
	first.process(maxParseStates)
	return &earleyParser{
		grammar: grammar,
		text:    text,
		lexer:   newLexer(text),
		table:   []*column{first},
		states:  len(first.states),
	}
}

func (parser *earleyParser) feed() ([]any, error) {
	for {
		token, err := parser.lexer.next()
		if err != nil {
			parser.table = append(parser.table, newColumn(parser.grammar, parser.current+1))
			message := parser.reportErrorCommon(err.Error(), "input (lexer error)")
			return nil, &ParseError{
				Kind: ParseErrorLexer, Message: message, Offset: parser.current, HasOffset: true,
			}
		}
		if token == nil {
			break
		}

		current := parser.table[parser.current]
		next := newColumn(parser.grammar, parser.current+1)
		parser.table = append(parser.table, next)
		for index := len(current.scannable) - 1; index >= 0; index-- {
			state := current.scannable[index]
			expected := state.rule.symbols[state.dot]
			if expected.name == token.Type {
				next.states = append(next.states, state.nextState(token))
			}
		}
		if !next.process(maxParseStates - parser.states) {
			return nil, &ParseError{Kind: ParseErrorLimit, Message: "query too complex"}
		}
		parser.states += len(next.states)
		if len(next.states) == 0 {
			message := parser.reportError(token)
			return nil, &ParseError{
				Kind: ParseErrorSyntax, Message: message, Offset: parser.current,
				HasOffset: true, Token: token,
			}
		}
		parser.current++
	}
	return parser.finish(), nil
}

func (parser *earleyParser) finish() []any {
	last := parser.table[len(parser.table)-1]
	results := make([]any, 0)
	for _, state := range last.states {
		if state.rule.name == parser.grammar.start && state.complete && state.reference == 0 {
			results = append(results, state.data)
		}
	}
	return results
}

func (parser *earleyParser) reportError(token *Token) string {
	display := token.Type + " token: " + jsonString(token.Value)
	return parser.reportErrorCommon(formatTokenError(parser.text, token, "Syntax error"), display)
}

func (parser *earleyParser) reportErrorCommon(lexerMessage, tokenDisplay string) string {
	lines := []string{lexerMessage}
	last := parser.table[len(parser.table)-2]
	expectant := make([]*state, 0)
	for _, state := range last.states {
		if !state.complete && state.rule.symbols[state.dot].terminal {
			expectant = append(expectant, state)
		}
	}
	if len(expectant) == 0 {
		lines = append(lines, "Unexpected "+tokenDisplay+". I did not expect any more input. Here is the state of my parse table:\n")
		parser.displayStateStack(last.states, &lines)
	} else {
		lines = append(lines, "Unexpected "+tokenDisplay+". Instead, I was expecting to see one of the following:\n")
		for _, current := range expectant {
			stack := parser.buildFirstStateStack(current, nil)
			if stack == nil {
				stack = []*state{current}
			}
			lines = append(lines, "A "+current.rule.symbols[current.dot].name+" token based on:")
			parser.displayStateStack(stack, &lines)
		}
	}
	lines = append(lines, "")
	return strings.Join(lines, "\n")
}

func (parser *earleyParser) buildFirstStateStack(current *state, visited []*state) []*state {
	for _, state := range visited {
		if state == current {
			return nil
		}
	}
	if len(current.wantedBy.states) == 0 {
		return []*state{current}
	}
	childVisited := make([]*state, 1, len(visited)+1)
	childVisited[0] = current
	childVisited = append(childVisited, visited...)
	child := parser.buildFirstStateStack(current.wantedBy.states[0], childVisited)
	if child == nil {
		return nil
	}
	return append([]*state{current}, child...)
}

func (parser *earleyParser) displayStateStack(stack []*state, lines *[]string) {
	lastDisplay := ""
	sameDisplayCount := 0
	for _, state := range stack {
		display := state.rule.display(state.dot)
		if display == lastDisplay {
			sameDisplayCount++
		} else {
			if sameDisplayCount > 0 {
				*lines = append(*lines, fmt.Sprintf("    ^ %d more lines identical to this", sameDisplayCount))
			}
			sameDisplayCount = 0
			*lines = append(*lines, "    "+display)
		}
		lastDisplay = display
	}
}
