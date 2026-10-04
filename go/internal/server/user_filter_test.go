package server

import (
	"errors"
	"strings"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/query"
)

func text(value string) *string { return &value }

func silent(string, ...any) {}

func TestNewUserFilterIsNilWithoutAFilter(t *testing.T) {
	users := []User{{Username: "a", Password: "x"}}
	filter, err := NewUserFilter(users, nil, silent)
	if filter != nil || err != nil {
		t.Errorf("filter %v, err %v", filter, err)
	}
}

func TestNewUserFilterRefusesAFilterItCannotUse(t *testing.T) {
	cases := map[string]string{
		"(":             "does not parse",
		"order by date": "no filter expression",
	}
	for filter, want := range cases {
		_, err := NewUserFilter(
			[]User{{Username: "agent", Filter: text(filter)}}, nil, silent,
		)
		if err == nil || !strings.Contains(err.Error(), want) ||
			!strings.Contains(err.Error(), `"agent"`) {
			t.Errorf("%q: err = %v, want %q naming agent", filter, err, want)
		}
	}
}

func TestPublicFilterYieldsToAConfiguredAnonymousUser(t *testing.T) {
	logged := []string{}
	logf := func(format string, _ ...any) { logged = append(logged, format) }

	users := []User{{Username: "anonymous", Filter: text("type:image")}}
	filter, err := NewUserFilter(users, text("year:2010"), logf)
	if err != nil {
		t.Fatal(err)
	}
	if len(filter.names) != 1 || len(logged) != 2 ||
		!strings.Contains(logged[0], "Can not set public filter") {
		t.Errorf("names %v, logged %q", filter.names, logged)
	}

	filter, err = NewUserFilter(
		[]User{{Username: "anonymous"}}, text("year:2010"), silent,
	)
	if err != nil || len(filter.names) != 1 {
		t.Errorf("an anonymous user without a filter: %v, %v", filter, err)
	}
}

func TestUserFilterLeavesAQueryWithoutARequestAlone(t *testing.T) {
	executor, err := NewQueryExecutor(QuerySettings{
		Users: []User{{Username: "agent", Filter: text("not object:boat")}},
	}, silent)
	if err != nil {
		t.Fatal(err)
	}

	for _, request := range []*PluginRequest{nil, {Username: "owner"}} {
		result, err := executor.Execute(
			t.Context(), nil, "", NewQueryContext(request, silent),
		)
		if err != nil || result.Stringified != "" {
			t.Errorf("%v: %q, %v", request, result.Stringified, err)
		}
	}
	result, err := executor.Execute(
		t.Context(), nil, "dog", NewQueryContext(&PluginRequest{Username: "agent"}, silent),
	)
	if err != nil || result.Stringified != "and(not(object = boat), dog)" {
		t.Errorf("agent: %q, %v", result.Stringified, err)
	}
}

func TestNewQueryExecutorRefusesAFilterNothingServes(t *testing.T) {
	_, err := NewQueryExecutor(QuerySettings{
		Users: []User{{Username: "agent", Filter: text("bogus:x")}},
	}, silent)
	if err == nil || !strings.Contains(err.Error(), "Unknown cmp mapping. key=bogus") ||
		!strings.Contains(err.Error(), `"agent"`) {
		t.Errorf("err = %v", err)
	}
}

func TestQueryText(t *testing.T) {
	text, display, err := QueryText(nil)
	if text != "" || display != "undefined" || err != nil {
		t.Errorf("no values: %q %q %v", text, display, err)
	}
	text, display, err = QueryText([]string{"dog"})
	if text != "dog" || display != "dog" || err != nil {
		t.Errorf("one value: %q %q %v", text, display, err)
	}
	_, display, err = QueryText([]string{"a", "b"})
	var failed *plugins.QueryError
	if display != "a,b" || !errors.As(err, &failed) || failed.Cause == nil ||
		err.Error() != "Failed to parse query 'a,b': TypeError: text?.trim is not a function" {
		t.Errorf("two values: %q %v", display, err)
	}
}

func TestErrorChainNamesTheCauseOnce(t *testing.T) {
	cause := errors.New("service is down")
	err := &plugins.QueryError{Message: "Failed to prepare query", Cause: cause}
	if got := ErrorChain(err); got != "Failed to prepare query: service is down" {
		t.Errorf("chain = %q", got)
	}
	wrapped := errors.Join(&query.UnknownKeyError{Key: "a", Op: ":"})
	if got := ErrorChain(wrapped); !strings.Contains(got, "key=a") {
		t.Errorf("chain = %q", got)
	}
}
