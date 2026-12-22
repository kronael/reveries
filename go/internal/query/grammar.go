package query

import "strings"

func queryGrammar() *grammar {
	n := nonterminal
	t := terminal
	r := func(name string, symbols []symbol, process postprocess) *rule {
		return &rule{name: name, symbols: symbols, postprocess: process}
	}
	id := func(data []any, _ int) any { return data[0] }

	rules := []*rule{
		r("Main", []symbol{n("_"), n("Query"), n("_")}, func(data []any, _ int) any { return data[1] }),
		r("Query", []symbol{n("Terms"), n("__"), n("OrderExpression")}, queryTermsOrder),
		r("Query", []symbol{n("OrderExpression")}, queryOrder),
		r("Query", []symbol{n("Terms")}, queryTerms),
		r("OrderExpression", []symbol{n("OrderBy"), n("__"), n("Order")}, orderExpression),
		r("OrderExpression", []symbol{n("OrderBy"), n("__"), n("Order"), n("__"), n("OrderDirection")}, orderExpressionDirection),
		r("OrderBy", []symbol{t("order"), n("_"), t("by")}, orderBy),
		r("OrderBy", []symbol{t("ORDER"), n("_"), t("BY")}, orderBy),
		r("Order", []symbol{t("identifier")}, orderKey),
		r("Order$subexpression$1", []symbol{t("count")}, nil),
		r("Order$subexpression$1", []symbol{t("COUNT")}, nil),
		r("Order", []symbol{n("Order$subexpression$1"), n("_"), t("lparen"), n("_"), t("identifier"), n("_"), t("rparen")}, orderFunction),
		r("OrderDirection$subexpression$1", []symbol{t("asc")}, nil),
		r("OrderDirection$subexpression$1", []symbol{t("ASC")}, nil),
		r("OrderDirection$subexpression$1", []symbol{t("desc")}, nil),
		r("OrderDirection$subexpression$1", []symbol{t("DESC")}, nil),
		r("OrderDirection", []symbol{n("OrderDirection$subexpression$1")}, orderDirection),
		r("Terms", []symbol{n("OrExpression"), n("__"), n("Terms")}, terms),
		r("Terms", []symbol{n("OrExpression")}, id),
		r("OrExpression$subexpression$1", []symbol{t("or")}, nil),
		r("OrExpression$subexpression$1", []symbol{t("OR")}, nil),
		r("OrExpression", []symbol{n("OrExpression"), n("__"), n("OrExpression$subexpression$1"), n("__"), n("AndExpression")}, orExpression),
		r("OrExpression", []symbol{n("AndExpression")}, id),
		r("AndExpression$subexpression$1", []symbol{t("and")}, nil),
		r("AndExpression$subexpression$1", []symbol{t("AND")}, nil),
		r("AndExpression", []symbol{n("AndExpression"), n("__"), n("AndExpression$subexpression$1"), n("__"), n("NotExpression")}, andExpression),
		r("AndExpression", []symbol{n("NotExpression")}, id),
		r("NotExpression$subexpression$1", []symbol{t("not")}, nil),
		r("NotExpression$subexpression$1", []symbol{t("NOT")}, nil),
		r("NotExpression", []symbol{n("NotExpression$subexpression$1"), n("__"), n("NotExpression")}, notExpression),
		r("NotExpression$subexpression$2", []symbol{t("not")}, nil),
		r("NotExpression$subexpression$2", []symbol{t("NOT")}, nil),
		r("NotExpression", []symbol{n("NotExpression$subexpression$2"), n("_"), t("lparen"), n("_"), n("Terms"), n("_"), t("rparen")}, notParenthesized),
		r("NotExpression", []symbol{n("Expression")}, id),
		r("Expression", []symbol{n("KeyValue")}, id),
		r("Expression", []symbol{n("CmpExpression")}, id),
		r("Expression", []symbol{n("ListExpression")}, id),
		r("Expression", []symbol{n("FunctionExpression")}, id),
		r("Expression", []symbol{t("lparen"), n("_"), n("Terms"), n("_"), t("rparen")}, parenthesized),
		r("Expression", []symbol{n("RangeValue")}, id),
		r("KeyValue", []symbol{t("identifier"), t("colon"), n("Value")}, keyValue),
		r("CmpExpression", []symbol{t("identifier"), n("_"), n("Comparator"), n("_"), n("Value")}, comparison),
		r("FunctionExpression", []symbol{n("CmpFunction"), n("_"), t("lparen"), n("_"), t("identifier"), n("_"), t("rparen"), n("_"), n("Comparator"), n("_"), n("Value")}, comparisonFunction),
		r("FunctionExpression", []symbol{n("ExistsFunction"), n("_"), t("lparen"), n("_"), t("identifier"), n("_"), t("rparen")}, existsFunctionExpression),
		r("CmpFunction$subexpression$1", []symbol{t("count")}, nil),
		r("CmpFunction$subexpression$1", []symbol{t("COUNT")}, nil),
		r("CmpFunction", []symbol{n("CmpFunction$subexpression$1")}, comparisonFunctionName),
		r("ExistsFunction$subexpression$1", []symbol{t("exists")}, nil),
		r("ExistsFunction$subexpression$1", []symbol{t("EXISTS")}, nil),
		r("ExistsFunction", []symbol{n("ExistsFunction$subexpression$1")}, existsFunction),
		r("Comparator$subexpression$1", []symbol{t("le")}, nil),
		r("Comparator$subexpression$1", []symbol{t("ge")}, nil),
		r("Comparator$subexpression$1", []symbol{t("ne")}, nil),
		r("Comparator$subexpression$1", []symbol{t("eq")}, nil),
		r("Comparator$subexpression$1", []symbol{t("lt")}, nil),
		r("Comparator$subexpression$1", []symbol{t("gt")}, nil),
		r("Comparator$subexpression$1", []symbol{t("tilde")}, nil),
		r("Comparator", []symbol{n("Comparator$subexpression$1")}, comparator),
		r("ListExpression", []symbol{t("identifier"), n("__"), n("AllIn"), n("__"), n("List")}, allIn),
		r("ListExpression$subexpression$1", []symbol{t("inOp")}, nil),
		r("ListExpression$subexpression$1", []symbol{t("IN")}, nil),
		r("ListExpression", []symbol{t("identifier"), n("__"), n("ListExpression$subexpression$1"), n("__"), n("List")}, inList),
		r("ListExpression$subexpression$2", []symbol{t("inOp")}, nil),
		r("ListExpression$subexpression$2", []symbol{t("IN")}, nil),
		r("ListExpression", []symbol{t("identifier"), n("__"), n("ListExpression$subexpression$2"), n("__"), n("Range")}, inRange),
		r("AllIn", []symbol{t("all"), n("__"), t("inOp")}, nil),
		r("AllIn", []symbol{t("ALL"), n("__"), t("IN")}, nil),
		r("List", []symbol{t("lparen"), n("_"), n("ListValues"), n("_"), t("rparen")}, list),
		r("ListValues", []symbol{n("Value")}, listValue),
		r("ListValues", []symbol{n("Value"), n("_"), t("comma"), n("_"), n("ListValues")}, listValuesComma),
		r("ListValues", []symbol{n("Value"), n("__"), n("ListValues")}, listValuesAdjacent),
		r("Range", []symbol{t("lbracket"), n("_"), n("RangeValue"), n("_"), t("colon"), n("_"), n("RangeValue"), n("_"), t("rbracket")}, rangeExpression),
		r("RangeValue", []symbol{t("text")}, textValue),
		r("RangeValue", []symbol{n("SimpleValue")}, id),
		r("Value", []symbol{t("text")}, textValue),
		r("Value", []symbol{n("ColonValue")}, id),
		r("ColonValue", []symbol{t("identifier"), t("colon"), n("ColonValue")}, colonIdentifier),
		r("ColonValue", []symbol{t("slash"), n("ColonValue")}, slashValue),
		r("ColonValue", []symbol{n("SimpleValue")}, id),
		r("SimpleValue", []symbol{t("slash"), n("SimpleValue")}, slashValue),
		r("SimpleValue", []symbol{t("identifier"), n("SimpleValue")}, simpleIdentifier),
		r("SimpleValue", []symbol{t("identifier")}, simpleValue),
		r("SimpleValue", []symbol{t("value")}, simpleValue),
		r("_$ebnf$1", []symbol{}, nil),
		r("_$ebnf$1", []symbol{n("_$ebnf$1"), t("ws")}, whitespaceAppend),
		r("_", []symbol{n("_$ebnf$1")}, func([]any, int) any { return nil }),
		r("__", []symbol{t("ws")}, nil),
	}
	return newGrammar(rules, "Main")
}

func tokenAt(data []any, index int) *Token {
	return data[index].(*Token)
}

func nodeAt(data []any, index int) *Node {
	return data[index].(*Node)
}

func subexpressionToken(data []any, index int) *Token {
	return data[index].([]any)[0].(*Token)
}

func queryTermsOrder(data []any, _ int) any {
	value := nodeAt(data, 0)
	return &Node{Type: "query", Value: value, HasValue: true, OrderBy: nodeAt(data, 2), HasOrderBy: true, Col: value.Col}
}

func queryOrder(data []any, _ int) any {
	order := nodeAt(data, 0)
	return &Node{Type: "query", OrderBy: order, HasOrderBy: true, Col: order.Col}
}

func queryTerms(data []any, _ int) any {
	value := nodeAt(data, 0)
	return &Node{Type: "query", Value: value, HasValue: true, Col: value.Col}
}

func orderExpression(data []any, _ int) any {
	orderBy := nodeAt(data, 0)
	return &Node{Type: "orderBy", Value: nodeAt(data, 2), HasValue: true,
		Direction: false, HasDirection: true, Col: orderBy.Col, Offset: orderBy.Offset}
}

func orderExpressionDirection(data []any, _ int) any {
	orderBy := nodeAt(data, 0)
	direction := nodeAt(data, 4)
	return &Node{Type: "orderBy", Value: nodeAt(data, 2), HasValue: true,
		Direction: direction.Value, HasDirection: true, Col: orderBy.Col, Offset: orderBy.Offset}
}

func orderBy(data []any, _ int) any {
	token := tokenAt(data, 0)
	return &Node{Col: token.Col, Offset: token.Offset}
}

func orderKey(data []any, _ int) any {
	token := tokenAt(data, 0)
	return valueText("orderKey", token.Value, token.Col)
}

func orderFunction(data []any, _ int) any {
	function := subexpressionToken(data, 0)
	return &Node{Type: "orderFn", Function: function.Value, HasFunction: true, Value: tokenAt(data, 4).Value, HasValue: true, Col: function.Col}
}

func orderDirection(data []any, _ int) any {
	token := subexpressionToken(data, 0)
	return valueText("orderDir", strings.ToLower(token.Value), token.Col)
}

func terms(data []any, _ int) any {
	left := nodeAt(data, 0)
	right := nodeAt(data, 2)
	values := []*Node{left, right}
	if right.Type == "terms" {
		values = append([]*Node{left}, right.Value.([]*Node)...)
	}
	return valueNodes("terms", values, left.Col)
}

func orExpression(data []any, _ int) any {
	left := nodeAt(data, 0)
	return valueNodes("or", []*Node{left, nodeAt(data, 4)}, left.Col)
}

func andExpression(data []any, _ int) any {
	left := nodeAt(data, 0)
	return valueNodes("and", []*Node{left, nodeAt(data, 4)}, left.Col)
}

func notExpression(data []any, _ int) any {
	token := subexpressionToken(data, 0)
	return valueNode("not", nodeAt(data, 2), token.Col)
}

func notParenthesized(data []any, _ int) any {
	token := subexpressionToken(data, 0)
	return valueNode("not", nodeAt(data, 4), token.Col)
}

func parenthesized(data []any, _ int) any {
	return valueNode("paren", nodeAt(data, 2), tokenAt(data, 0).Col)
}

func keyValue(data []any, _ int) any {
	token := tokenAt(data, 0)
	return &Node{Type: "keyValue", Key: token.Value, HasKey: true, Value: nodeAt(data, 2), HasValue: true, Col: token.Col}
}

func comparison(data []any, _ int) any {
	token := tokenAt(data, 0)
	comparator := nodeAt(data, 2)
	return &Node{Type: "cmp", Key: token.Value, HasKey: true, Operation: comparator.Value.(string), HasOperation: true, Value: nodeAt(data, 4), HasValue: true, Col: token.Col}
}

func comparisonFunction(data []any, _ int) any {
	function := nodeAt(data, 0)
	comparator := nodeAt(data, 8)
	return &Node{Type: "cmpFn", Function: function.Value.(string), HasFunction: true, Key: tokenAt(data, 4).Value, HasKey: true, Operation: comparator.Value.(string), HasOperation: true, Value: nodeAt(data, 10), HasValue: true, Col: function.Col}
}

func existsFunctionExpression(data []any, _ int) any {
	function := nodeAt(data, 0)
	return &Node{Type: "existsFn", Key: tokenAt(data, 4).Value, HasKey: true, Col: function.Col}
}

func comparisonFunctionName(data []any, _ int) any {
	token := subexpressionToken(data, 0)
	return valueText("countFn", "count", token.Col)
}

func existsFunction(data []any, _ int) any {
	token := subexpressionToken(data, 0)
	return valueText("existsFn", "has", token.Col)
}

func comparator(data []any, _ int) any {
	token := subexpressionToken(data, 0)
	return valueText("comp", token.Value, token.Col)
}

func allIn(data []any, _ int) any {
	token := tokenAt(data, 0)
	list := nodeAt(data, 4)
	return &Node{Type: "allIn", Key: token.Value, HasKey: true, Value: list.Value, HasValue: true, Col: token.Col}
}

func inList(data []any, _ int) any {
	token := tokenAt(data, 0)
	list := nodeAt(data, 4)
	return &Node{Type: "inList", Key: token.Value, HasKey: true, Value: list.Value, HasValue: true, Col: token.Col}
}

func inRange(data []any, _ int) any {
	token := tokenAt(data, 0)
	rangeNode := nodeAt(data, 4)
	return &Node{Type: "inRange", Key: token.Value, HasKey: true, Value: rangeNode.Value, HasValue: true, Col: token.Col}
}

func list(data []any, _ int) any {
	return valueNodes("list", data[2].([]*Node), tokenAt(data, 0).Col)
}

func listValue(data []any, _ int) any {
	return []*Node{nodeAt(data, 0)}
}

func listValuesComma(data []any, _ int) any {
	return append([]*Node{nodeAt(data, 0)}, data[4].([]*Node)...)
}

func listValuesAdjacent(data []any, _ int) any {
	return append([]*Node{nodeAt(data, 0)}, data[2].([]*Node)...)
}

func rangeExpression(data []any, _ int) any {
	return valueNodes("range", []*Node{nodeAt(data, 2), nodeAt(data, 6)}, tokenAt(data, 0).Col)
}

func textValue(data []any, _ int) any {
	token := tokenAt(data, 0)
	return valueText("text", token.Value, token.Col)
}

func colonIdentifier(data []any, _ int) any {
	token := tokenAt(data, 0)
	return valueText("value", token.String()+tokenAt(data, 1).Value+nodeAt(data, 2).Value.(string), token.Col)
}

func slashValue(data []any, _ int) any {
	token := tokenAt(data, 0)
	return valueText("value", token.Value+nodeAt(data, 1).Value.(string), token.Col)
}

func simpleIdentifier(data []any, _ int) any {
	token := tokenAt(data, 0)
	return valueText("value", token.Value+nodeAt(data, 1).Value.(string), token.Col)
}

func simpleValue(data []any, _ int) any {
	token := tokenAt(data, 0)
	return valueText("value", token.String(), token.Col)
}

func whitespaceAppend(data []any, _ int) any {
	values := append([]any{}, data[0].([]any)...)
	return append(values, data[1])
}
