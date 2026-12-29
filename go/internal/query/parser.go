package query

import (
	"fmt"
	"strings"
	"unicode"
)

// A query runs each of its conditions on each photo, so both its length and
// its number of conditions are bounded.
const (
	MaxLength     = 65536
	maxConditions = 500
)

// ParseError is what is wrong with a query, in words for the person who wrote
// it.
type ParseError struct {
	Message string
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

type parser struct {
	tokens     []*token
	at         int
	conditions int
	// line and col are the end of the query.
	line, col int
}

// syntaxError unwinds the parser to Parse.
type syntaxError string

// Parse reads a query by recursive descent: one function for each rule. Its
// error names the first mistake.
func Parse(text string) (node *Node, err error) {
	if len(text) > MaxLength {
		return nil, &ParseError{Message: "the query is longer than 65,536 bytes"}
	}
	if strings.TrimFunc(text, func(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' }) == "" {
		return emptyQuery, nil
	}
	p := &parser{}
	lexer := newLexer(text)
	for next := lexer.next(); next != nil; next = lexer.next() {
		p.tokens = append(p.tokens, next)
	}
	p.line, p.col = lexer.line, lexer.col
	defer func() {
		switch failure := recover().(type) {
		case nil:
		case syntaxError:
			node, err = nil, &ParseError{Message: string(failure)}
		default:
			panic(failure)
		}
	}()
	return p.query(), nil
}

// fail stops the parse at a token, or at the end of the query when it is nil.
func (p *parser) fail(at *token, what string) {
	line, col := p.line, p.col
	if at != nil {
		line, col = at.line, at.col
	}
	panic(syntaxError(fmt.Sprintf("%s at line %d, column %d", what, line, col)))
}

func (p *parser) unexpected(at *token) {
	p.fail(at, fmt.Sprintf("unexpected %q", Excerpt(at.text, 40)))
}

// Excerpt is text, or its first most runes and "..." when it is longer.
func Excerpt(text string, most int) string {
	count := 0
	for index := range text {
		if count == most {
			return text[:index] + "..."
		}
		count++
	}
	return text
}

func (p *parser) peek(ahead int) string {
	if p.at+ahead < len(p.tokens) {
		return strings.ToLower(p.tokens[p.at+ahead].kind)
	}
	return ""
}

func (p *parser) take(kinds ...string) *token {
	kind := p.peek(0)
	for _, want := range kinds {
		if kind != "" && kind == strings.ToLower(want) {
			p.at++
			return p.tokens[p.at-1]
		}
	}
	if p.at == len(p.tokens) {
		p.fail(nil, "the query ends too early")
	}
	p.unexpected(p.tokens[p.at])
	return nil
}

func (p *parser) space() {
	if p.peek(0) == "ws" {
		p.at++
	}
}

// after is the kind of the next token that is no space.
func (p *parser) after() string {
	if p.peek(0) == "ws" {
		return p.peek(1)
	}
	return p.peek(0)
}

func (p *parser) query() *Node {
	p.space()
	query := &Node{Type: "query"}
	if p.peek(0) != "order" {
		value := p.terms()
		query.Value, query.HasValue, query.Col = value, true, value.Col
	}
	if p.after() == "order" {
		if query.HasValue {
			p.take("ws")
		}
		query.OrderBy, query.HasOrderBy = p.order(), true
		if !query.HasValue {
			query.Col = query.OrderBy.Col
		}
	}
	p.space()
	if p.at < len(p.tokens) {
		p.take()
	}
	return query
}

func (p *parser) order() *Node {
	order := p.take("order")
	p.space()
	p.sameCase(order, p.take("by"))
	p.take("ws")
	node := &Node{Type: "orderBy", HasValue: true, Direction: false, HasDirection: true, Col: order.col, Offset: order.offset}
	if count := p.peek(0); count == "count" {
		function := p.take("count")
		node.Value = &Node{Type: "orderFn", Function: function.value, HasFunction: true, Value: p.argument().value, HasValue: true, Col: function.col}
	} else {
		key := p.take("identifier")
		node.Value = valueText("orderKey", key.value, key.col)
	}
	if direction := p.after(); direction == "asc" || direction == "desc" {
		p.take("ws")
		node.Direction = strings.ToLower(p.take("asc", "desc").value)
	}
	return node
}

func (p *parser) sameCase(left, right *token) {
	if (strings.ToUpper(left.value) == left.value) != (strings.ToUpper(right.value) == right.value) {
		p.unexpected(right)
	}
}

func (p *parser) argument() *token {
	p.space()
	p.take("lparen")
	p.space()
	name := p.take("identifier")
	p.space()
	p.take("rparen")
	return name
}

func (p *parser) terms() *Node {
	values := []*Node{p.joined("or")}
	for next := p.after(); p.peek(0) == "ws" && next != "ws" && next != "" && next != "order" && next != "rparen"; next = p.after() {
		p.space()
		values = append(values, p.joined("or"))
	}
	if len(values) == 1 {
		return values[0]
	}
	return valueNodes("terms", values, values[0].Col)
}

func (p *parser) joined(word string) *Node {
	operand := p.not
	if word == "or" {
		operand = func() *Node { return p.joined("and") }
	}
	left := operand()
	for p.peek(0) == "ws" && p.peek(1) == word {
		p.at += 2
		p.take("ws")
		left = valueNodes(word, []*Node{left, operand()}, left.Col)
	}
	return left
}

func (p *parser) not() *Node {
	if p.peek(0) != "not" {
		return p.expression()
	}
	not := p.take("not")
	if p.after() == "lparen" {
		p.space()
		return valueNode("not", p.group().Value.(*Node), not.col)
	}
	p.take("ws")
	return valueNode("not", p.not(), not.col)
}

func (p *parser) group() *Node {
	open := p.take("lparen")
	p.space()
	inner := p.terms()
	p.space()
	p.take("rparen")
	return valueNode("paren", inner, open.col)
}

var comparisonKinds = []string{"le", "ge", "ne", "eq", "lt", "gt", "tilde"}

func (p *parser) compare(node *Node) *Node {
	p.space()
	node.Operation, node.HasOperation = p.take(comparisonKinds...).value, true
	p.space()
	node.Value, node.HasValue = p.value(true), true
	return node
}

func (p *parser) expression() *Node {
	first := p.peek(0)
	if first == "lparen" {
		return p.group()
	}
	if p.conditions++; p.conditions > maxConditions {
		p.fail(p.tokens[p.at], "the query has more than 500 conditions")
	}
	switch first {
	case "count":
		function := p.take("count")
		return p.compare(&Node{Type: "cmpFn", Function: "count", HasFunction: true, Key: p.argument().value, HasKey: true, Col: function.col})
	case "exists":
		function := p.take("exists")
		return &Node{Type: "existsFn", Key: p.argument().value, HasKey: true, Col: function.col}
	case "identifier":
		if p.peek(1) == "colon" {
			key := p.take("identifier")
			p.at++
			return &Node{Type: "keyValue", Key: key.value, HasKey: true, Value: p.value(true), HasValue: true, Col: key.col}
		}
		at := p.at
		key := p.take("identifier")
		next := p.after()
		for _, kind := range comparisonKinds {
			if next == kind {
				return p.compare(&Node{Type: "cmp", Key: key.value, HasKey: true, Col: key.col})
			}
		}
		if p.peek(0) == "ws" && (next == "in" || next == "inop" || next == "all") {
			p.space()
			return p.membership(key)
		}
		p.at = at
	}
	return p.value(false)
}

func (p *parser) membership(key *token) *Node {
	node := &Node{Type: "inList", Key: key.value, HasKey: true, HasValue: true, Col: key.col}
	if p.peek(0) == "all" {
		all := p.take("all")
		p.take("ws")
		p.sameCase(all, p.take("in", "inOp"))
		node.Type = "allIn"
	} else {
		p.take("in", "inOp")
	}
	p.take("ws")
	if node.Type == "inList" && p.peek(0) == "lbracket" {
		p.at++
		p.space()
		low := p.value(false)
		p.space()
		p.take("colon")
		p.space()
		high := p.value(false)
		p.space()
		p.take("rbracket")
		node.Type, node.Value = "inRange", []*Node{low, high}
		return node
	}
	p.take("lparen")
	p.space()
	values := []*Node{p.value(true)}
	for p.after() != "rparen" {
		if p.after() == "comma" {
			p.space()
			p.at++
			p.space()
		} else {
			p.take("ws")
		}
		values = append(values, p.value(true))
	}
	p.space()
	p.take("rparen")
	node.Value = values
	return node
}

// value reads quoted text, or the adjacent tokens of a bare value.
func (p *parser) value(colons bool) *Node {
	if p.peek(0) == "text" {
		text := p.take("text")
		return valueText("text", text.value, text.col)
	}
	first := p.at
	for p.peek(0) == "slash" || p.peek(0) == "identifier" && (p.peek(1) == "identifier" || p.peek(1) == "value" || p.peek(1) == "slash") ||
		colons && p.peek(0) == "identifier" && p.peek(1) == "colon" {
		if p.take("slash", "identifier").kind == "slash" {
			continue
		}
		if colons = colons && p.peek(0) == "colon"; colons {
			p.at++
		}
	}
	// A folder may end with its slash.
	if p.at == first || p.tokens[p.at-1].kind != "slash" || p.peek(0) == "identifier" || p.peek(0) == "value" {
		p.take("identifier", "value")
	}
	var text strings.Builder
	for _, token := range p.tokens[first:p.at] {
		text.WriteString(token.value)
	}
	return valueText("value", text.String(), p.tokens[first].col)
}
