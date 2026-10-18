package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/query"
)

func TestNewQueryContextRefusesAComparisonNothingServes(t *testing.T) {
	logged := []string{}
	context := NewQueryContext(nil, func(format string, args ...any) {
		logged = append(logged, fmt.Sprintf(format, args...))
	})

	tests := []struct {
		node *query.Node
		want string
	}{
		{&query.Node{Type: "cmp", Key: "bogus", Operation: "="}, "Unknown cmp mapping. key=bogus, op=="},
		{&query.Node{Type: "keyValue", Key: "date"}, "Unknown cmp mapping. key=date, op=:"},
	}
	for _, test := range tests {
		_, err := context.HandleError(test.node, context, "ignored")
		var unknown *query.UnknownKeyError
		if !errors.As(err, &unknown) || err.Error() != test.want {
			t.Errorf("%s: err = %v", test.node.Type, err)
		}
	}
	if len(logged) != 0 {
		t.Errorf("logged = %v", logged)
	}
}

func TestNewQueryContextRefusesAnExpressionNothingServes(t *testing.T) {
	logged := []string{}
	context := NewQueryContext(nil, func(format string, args ...any) {
		logged = append(logged, fmt.Sprintf(format, args...))
	})

	tests := []struct {
		node   *query.Node
		reason string
		want   string
	}{
		{&query.Node{Type: "existsFn"}, "Unknown exists mapping. key=tag is unknown", "Unknown exists mapping. key=tag is unknown"},
		{&query.Node{Type: "inList"}, "Unknown inList compare mapping. key=tag is unknown", "Unknown inList compare mapping. key=tag is unknown"},
		{&query.Node{Type: "inRange"}, "", "Unknown inRange expression"},
	}
	for _, test := range tests {
		handled, err := context.HandleError(test.node, context, test.reason)
		var unserved *query.UnservedExpressionError
		if handled || !errors.As(err, &unserved) || err.Error() != test.want {
			t.Errorf("%s: handled %v, err %v", test.node.Type, handled, err)
		}
	}
	if len(logged) != 0 {
		t.Errorf("logged = %v", logged)
	}
}

func TestNewQueryContextLogsAnUnknownOrdering(t *testing.T) {
	logged := []string{}
	context := NewQueryContext(nil, func(format string, args ...any) {
		logged = append(logged, fmt.Sprintf(format, args...))
	})

	for _, node := range []*query.Node{{Type: "orderKey"}, {Type: "orderFn"}} {
		if handled, err := context.HandleError(node, context, "reason"); handled || err != nil {
			t.Errorf("%s: handled %v, err %v", node.Type, handled, err)
		}
	}

	want := []string{"Query error occured: reason", "Query error occured: reason"}
	if fmt.Sprint(logged) != fmt.Sprint(want) {
		t.Errorf("logged = %v", logged)
	}
}

func TestNewQueryContextCarriesTheRequest(t *testing.T) {
	none := NewQueryContext(nil, nil)
	if _, present := none.Plugin["req"]; present {
		t.Error("a query without a request carries one")
	}

	request := &PluginRequest{Username: "agent"}
	with := NewQueryContext(request, nil)
	if with.Plugin["req"] != request {
		t.Errorf("req = %v", with.Plugin["req"])
	}
}

func TestNewQueryContextTextIsTheEntrySearchText(t *testing.T) {
	entry, err := query.DecodeEntry(json.RawMessage(
		`{"id":"abcdefghijklmnop","type":"image","files":[{"filename":"A.jpg"}]}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	text, err := NewQueryContext(nil, nil).Text(entry)
	if err != nil || text != "abcdefghij image    a.jpg     " {
		t.Errorf("text = %q, err = %v", text, err)
	}
}
