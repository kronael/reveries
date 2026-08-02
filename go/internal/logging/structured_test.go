package logging

import (
	"bytes"
	"errors"
	"math"
	"sync"
	"testing"
	"time"
)

var structuredTestTime = time.Date(
	2024, time.February, 29, 23, 4, 5, 678_000_000, time.UTC,
)

func TestFactoryMatchesPinoRootAndChildBehavior(t *testing.T) {
	t.Parallel()

	factory := structuredTestFactory()
	if factory.GetInstance() != nil {
		t.Fatal("GetInstance before initialization returned a logger")
	}
	if err := factory.Add(Destination{}); err != nil {
		t.Fatalf("Add before initialization error = %v", err)
	}

	root, err := factory.Logger(Module("ignored"))
	if err != nil {
		t.Fatal(err)
	}
	if factory.GetInstance() != root {
		t.Fatal("GetInstance did not return the root logger")
	}
	if len(root.Bindings()) != 0 {
		t.Fatalf("root bindings = %#v, want empty", root.Bindings())
	}

	module, err := factory.Logger(Module("child"))
	if err != nil {
		t.Fatal(err)
	}
	assertFields(t, module.Bindings(), Object{{Name: "module", Value: "child"}})

	bound, err := factory.Logger(Bindings(Object{
		{Name: "z", Value: 1},
		{Name: "a", Value: 2},
	}))
	if err != nil {
		t.Fatal(err)
	}
	assertFields(t, bound.Bindings(), Object{
		{Name: "z", Value: 1},
		{Name: "a", Value: 2},
	})

	empty, err := factory.Logger(Option{Kind: OptionNumber})
	if err != nil {
		t.Fatal(err)
	}
	if len(empty.Bindings()) != 0 {
		t.Fatalf("numeric child bindings = %#v, want empty", empty.Bindings())
	}
	for _, option := range []Option{{Kind: OptionNull}, {Kind: OptionUndefined}} {
		if _, err := factory.Logger(option); !errors.Is(err, ErrMissingBindings) {
			t.Fatalf("Logger(%q) error = %v", option.Kind, err)
		}
	}
}

func TestLoggerPreservesOrderDuplicatesAndMethodLevel(t *testing.T) {
	t.Parallel()

	factory := structuredTestFactory()
	root, err := factory.Logger(Option{})
	if err != nil {
		t.Fatal(err)
	}
	child, err := factory.Logger(Bindings(Object{
		{Name: "module", Value: "bound"},
		{Name: "z", Value: 1},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var trace bytes.Buffer
	var fatal bytes.Buffer
	if err := factory.Add(Destination{MinLevel: LevelTrace, Writer: &trace}); err != nil {
		t.Fatal(err)
	}
	if err := factory.Add(Destination{MinLevel: LevelFatal, Writer: &fatal}); err != nil {
		t.Fatal(err)
	}

	levels := []Level{
		LevelTrace, LevelDebug, LevelInfo, LevelWarn, LevelError, LevelFatal,
	}
	for _, level := range levels {
		if err := root.Log(level, level.String(), nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := child.Info("collision", Object{
		{Name: "level", Value: 60},
		{Name: "module", Value: "event"},
		{Name: "a", Value: 1},
		{Name: "z", Value: 2},
	}); err != nil {
		t.Fatal(err)
	}

	want := ""
	for _, level := range levels {
		want += structuredPrefix(level) +
			`"levelName":"` + level.String() + `","msg":"` + level.String() + `"}` + "\n"
	}
	want += structuredPrefix(LevelInfo) +
		`"module":"bound","z":1,"levelName":"info","level":60,` +
		`"module":"event","a":1,"z":2,"msg":"collision"}` + "\n"
	if trace.String() != want {
		t.Fatalf("trace output = %q, want %q", trace.String(), want)
	}
	wantFatal := structuredPrefix(LevelFatal) +
		`"levelName":"fatal","msg":"fatal"}` + "\n"
	if fatal.String() != wantFatal {
		t.Fatalf("fatal output = %q, want %q", fatal.String(), wantFatal)
	}
}

func TestLoggerMatchesDurationAndArgumentEdges(t *testing.T) {
	t.Parallel()

	output, logger := structuredTestLogger(t)
	now := float64(structuredTestTime.UnixMilli())
	calls := [][]Argument{
		{{Kind: ArgumentNumber, Number: now - 125}, {Kind: ArgumentString, String: "elapsed"}},
		{{Kind: ArgumentNumber}, {Kind: ArgumentString, String: "zero"}},
		{{Kind: ArgumentNumber, Number: math.NaN()}, {Kind: ArgumentString, String: "nan"}},
		{{Kind: ArgumentNumber, Number: math.Inf(1)}, {Kind: ArgumentString, String: "infinity"}},
		{{Kind: ArgumentNumber, Number: 123}},
		{{Kind: ArgumentNull}},
		{{Kind: ArgumentUndefined}},
	}
	for _, arguments := range calls {
		if err := logger.LogArgs(LevelInfo, arguments); err != nil {
			t.Fatal(err)
		}
	}
	want := structuredPrefix(LevelInfo) +
		`"levelName":"info","duration":125,"msg":"elapsed"}` + "\n" +
		structuredPrefix(LevelInfo) +
		`"levelName":"info","duration":1709247845678,"msg":"zero"}` + "\n" +
		structuredPrefix(LevelInfo) +
		`"levelName":"info","duration":1709247845678,"msg":"nan"}` + "\n" +
		structuredPrefix(LevelInfo) +
		`"levelName":"info","duration":null,"msg":"infinity"}` + "\n" +
		structuredPrefix(LevelInfo) +
		`"levelName":"info","msg":123}` + "\n" +
		structuredPrefix(LevelInfo) +
		`"levelName":"info","msg":null}` + "\n" +
		structuredPrefix(LevelInfo) + `"levelName":"info"}` + "\n"
	if output.String() != want {
		t.Fatalf("output = %q, want %q", output.String(), want)
	}

	if err := logger.LogArgs(LevelInfo, []Argument{
		{Kind: ArgumentNull}, {Kind: ArgumentString, String: "message"},
	}); !errors.Is(err, ErrNullArgument) {
		t.Fatalf("paired null error = %v", err)
	}
	if err := logger.LogArgs(LevelInfo, []Argument{
		{Kind: ArgumentUndefined}, {Kind: ArgumentString, String: "message"},
	}); !errors.Is(err, ErrUndefinedArgument) {
		t.Fatalf("paired undefined error = %v", err)
	}
}

func TestLoggerMatchesErrorSerializationAndMutation(t *testing.T) {
	t.Parallel()

	output, logger := structuredTestLogger(t)
	lone := &ErrorValue{Type: "Error", Message: "alone", Stack: "Error: alone\n    at lone.js:1:1"}
	paired := &ErrorValue{Type: "Error", Message: "paired", Stack: "Error: paired\n    at pair.js:2:2"}
	plain := Object{
		{Name: "message", Value: "plain"},
		{Name: "stack", Value: "plain\nline"},
		{Name: "code", Value: "E_PLAIN"},
	}
	if err := logger.LogError(LevelError, nil, "", false); !errors.Is(err, ErrNilError) {
		t.Fatalf("nil LogError error = %v", err)
	}
	if err := logger.LogArgs(LevelError, []Argument{{Kind: ArgumentError, Error: lone}}); err != nil {
		t.Fatal(err)
	}
	if lone.StackLines != nil {
		t.Fatalf("lone error stack mutated to %#v", lone.StackLines)
	}
	if err := logger.LogArgs(LevelError, []Argument{
		{Kind: ArgumentError, Error: paired},
		{Kind: ArgumentString, String: "explicit"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := logger.LogArgs(LevelWarn, []Argument{
		{Kind: ArgumentObject, Fields: plain},
		{Kind: ArgumentString, String: "plain explicit"},
	}); err != nil {
		t.Fatal(err)
	}
	assertStrings(t, paired.StackLines, []string{"Error: paired", "    at pair.js:2:2"})
	stack, ok := plain[1].Value.([]string)
	if !ok {
		t.Fatalf("plain stack = %#v, want []string", plain[1].Value)
	}
	assertStrings(t, stack, []string{"plain", "line"})

	want := structuredPrefix(LevelError) +
		`"levelName":"error","err":{"type":"Error","message":"alone",` +
		`"stack":"Error: alone\n    at lone.js:1:1"},"msg":"alone"}` + "\n" +
		structuredPrefix(LevelError) +
		`"levelName":"error","err":{"type":"Error","message":"paired",` +
		`"stack":["Error: paired","    at pair.js:2:2"]},"msg":"explicit"}` + "\n" +
		structuredPrefix(LevelWarn) +
		`"levelName":"warn","message":"plain","stack":["plain","line"],` +
		`"code":"E_PLAIN","msg":"plain explicit"}` + "\n"
	if output.String() != want {
		t.Fatalf("output = %q, want %q", output.String(), want)
	}
}

func TestLoggerSurfacesWriterErrorsAndIsRaceSafe(t *testing.T) {
	want := errors.New("write failed")
	factory := structuredTestFactory()
	logger, err := factory.Logger(Option{})
	if err != nil {
		t.Fatal(err)
	}
	if err := factory.Add(Destination{
		MinLevel: LevelInfo,
		Writer:   errorWriter{err: want},
	}); err != nil {
		t.Fatal(err)
	}
	if err := logger.Info("failure", nil); !errors.Is(err, want) {
		t.Fatalf("Info error = %v", err)
	}

	concurrentFactory := structuredTestFactory()
	root, err := concurrentFactory.Logger(Option{})
	if err != nil {
		t.Fatal(err)
	}
	var output lockedBuffer
	if err := concurrentFactory.Add(Destination{
		MinLevel: LevelTrace,
		Writer:   &output,
	}); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for index := 0; index < 16; index++ {
		group.Add(1)
		go func() {
			defer group.Done()
			child, childErr := concurrentFactory.Logger(Module("worker"))
			if childErr != nil {
				t.Error(childErr)
				return
			}
			if logErr := child.Debug("work", nil); logErr != nil {
				t.Error(logErr)
			}
			if logErr := root.Trace("root", nil); logErr != nil {
				t.Error(logErr)
			}
		}()
	}
	group.Wait()
}

func structuredTestFactory() *Factory {
	return NewFactory(Config{
		Clock: func() time.Time { return structuredTestTime },
		PID:   4242, Hostname: "host",
	})
}

func structuredTestLogger(t *testing.T) (*bytes.Buffer, *Logger) {
	t.Helper()
	factory := structuredTestFactory()
	logger, err := factory.Logger(Option{})
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := factory.Add(Destination{MinLevel: LevelTrace, Writer: &output}); err != nil {
		t.Fatal(err)
	}
	return &output, logger
}

func structuredPrefix(level Level) string {
	return `{"level":` + levelNumber(level) +
		`,"time":"2024-02-29T23:04:05.678Z","pid":4242,"hostname":"host",`
}

func levelNumber(level Level) string {
	switch level {
	case LevelTrace:
		return "10"
	case LevelDebug:
		return "20"
	case LevelInfo:
		return "30"
	case LevelWarn:
		return "40"
	case LevelError:
		return "50"
	case LevelFatal:
		return "60"
	default:
		return ""
	}
}

func assertFields(t *testing.T, got, want Object) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("fields = %#v, want %#v", got, want)
	}
	for index := range got {
		if got[index].Name != want[index].Name || got[index].Value != want[index].Value {
			t.Fatalf("fields = %#v, want %#v", got, want)
		}
	}
}

func assertStrings(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("strings = %#v, want %#v", got, want)
	}
	for index := range got {
		if got[index] != want[index] {
			t.Fatalf("strings = %#v, want %#v", got, want)
		}
	}
}

type lockedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (buffer *lockedBuffer) Write(data []byte) (int, error) {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	return buffer.buffer.Write(data)
}
