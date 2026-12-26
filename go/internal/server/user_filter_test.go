package server

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/plugins"
	"github.com/kronael/reveries/go/internal/query"
)

func text(value string) *string { return &value }

func silent(string, ...any) {}

func TestNewUserFilterIsNilWithoutUsersAndFilters(t *testing.T) {
	filter, err := NewUserFilter(nil, nil, silent)
	if filter != nil || err != nil {
		t.Errorf("filter %v, err %v", filter, err)
	}
}

func TestUsersWithoutAPublicFilterLeaveAnonymousNothing(t *testing.T) {
	users := []User{{Username: "a", Password: "x"}}
	filter, err := NewUserFilter(users, nil, silent)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(filter.names, []string{"a", AnonymousUsername}) {
		t.Errorf("names %v, want a and anonymous", filter.names)
	}

	executor, err := NewQueryExecutor(QuerySettings{Users: users}, silent)
	if err != nil {
		t.Fatal(err)
	}
	anonymous, err := executor.Execute(
		t.Context(), nil, "", NewQueryContext(&PluginRequest{Username: "anonymous"}, silent),
	)
	if err != nil || formatAST(anonymous.QueryAST) != "and(id = 0, not(id = 0), not(tag = hidden))" {
		t.Errorf("anonymous: %q, %v", formatAST(anonymous.QueryAST), err)
	}
	named, err := executor.Execute(
		t.Context(), nil, "", NewQueryContext(&PluginRequest{Username: "a"}, silent),
	)
	if err != nil || formatAST(named.QueryAST) != "not(tag = hidden)" {
		t.Errorf("a: %q, %v", formatAST(named.QueryAST), err)
	}
}

func TestAConfiguredAnonymousFilterReplacesTheDefaultWithoutALog(t *testing.T) {
	logged := []string{}
	logf := func(format string, _ ...any) { logged = append(logged, format) }

	users := []User{
		{Username: "a", Password: "x", Admin: true},
		{Username: "anonymous", Filter: text("type:image")},
	}
	filter, err := NewUserFilter(users, nil, logf)
	if err != nil {
		t.Fatal(err)
	}
	if len(filter.names) != 1 || len(logged) != 1 ||
		strings.Contains(logged[0], "public filter") {
		t.Errorf("names %v, logged %q", filter.names, logged)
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
		if err != nil || formatAST(result.QueryAST) != "" {
			t.Errorf("%v: %q, %v", request, formatAST(result.QueryAST), err)
		}
	}
	result, err := executor.Execute(
		t.Context(), nil, "dog", NewQueryContext(&PluginRequest{Username: "agent"}, silent),
	)
	if err != nil || formatAST(result.QueryAST) != "and(not(object = boat), not(tag = hidden), dog)" {
		t.Errorf("agent: %q, %v", formatAST(result.QueryAST), err)
	}
}

func TestARequestWithoutAUserAsksAsAnonymous(t *testing.T) {
	executor, err := NewQueryExecutor(QuerySettings{PublicFilter: text("not object:boat")}, silent)
	if err != nil {
		t.Fatal(err)
	}
	for username, want := range map[string]string{
		"":      "and(not(object = boat), not(tag = hidden))",
		"alice": "",
	} {
		result, err := executor.Execute(
			t.Context(), nil, "", NewQueryContext(&PluginRequest{Username: username}, silent),
		)
		if err != nil || formatAST(result.QueryAST) != want {
			t.Errorf("%q: %q, %v", username, formatAST(result.QueryAST), err)
		}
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

func TestNewQueryExecutorRefusesASemanticFilterWithoutAskingTheService(t *testing.T) {
	stub := newEmbeddingStub(t, map[string]stubAnswer{"dog": vectorAnswer("v1", 1, 0)})
	cases := []struct {
		settings QuerySettings
		name     string
	}{
		{
			QuerySettings{Users: []User{{Username: "agent", Filter: text("semantic:dog")}}},
			"agent",
		},
		{
			QuerySettings{Users: []User{{
				Username: "agent", Filter: text("object:boat and not semantic:dog"),
			}}},
			"agent",
		},
		{QuerySettings{PublicFilter: text("semantic:dog")}, AnonymousUsername},
	}
	for _, test := range cases {
		test.settings.APIServerURL = stub.URL
		test.settings.APIServerTimeout = time.Second
		_, err := NewQueryExecutor(test.settings, silent)
		if err == nil || !strings.Contains(err.Error(), `"`+test.name+`"`) ||
			!strings.Contains(err.Error(), "semantic") {
			t.Errorf("%s: err = %v, want an error naming the user", test.name, err)
		}
	}
	if got := stub.calls(); len(got) != 0 {
		t.Errorf("the service was asked for %q", got)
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
		err.Error() != "Failed to parse query 'a,b': multiple q parameters" {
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

// A list or function expression nothing serves, such as "exists(tag)", fails
// the startup check instead of showing the user the whole library.
func TestNewQueryExecutorRefusesAFilterWithAnExpressionNothingServes(t *testing.T) {
	for _, filter := range []string{"tag in (public)", "exists(tag)", "count(face) > 0"} {
		_, err := NewQueryExecutor(QuerySettings{
			Users: []User{{Username: "guest", Filter: text(filter)}},
		}, silent)
		if err == nil || !strings.Contains(err.Error(), `"guest"`) {
			t.Errorf("%s: err = %v, want an error naming guest", filter, err)
		}
	}
}
