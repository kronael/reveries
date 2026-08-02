package logging

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"time"
)

type Field struct {
	Name  string
	Value any
}

type Object []Field

type Undefined struct{}

type OptionKind string

const (
	OptionUndefined OptionKind = "undefined"
	OptionNull      OptionKind = "null"
	OptionString    OptionKind = "string"
	OptionObject    OptionKind = "object"
	OptionNumber    OptionKind = "number"
)

type Option struct {
	Kind   OptionKind
	String string
	Fields Object
}

func Module(name string) Option {
	return Option{Kind: OptionString, String: name}
}

func Bindings(fields Object) Option {
	return Option{Kind: OptionObject, Fields: fields}
}

type Config struct {
	Clock    func() time.Time
	PID      int
	Hostname string
	Router   *Router
}

type Factory struct {
	mu       sync.Mutex
	clock    func() time.Time
	pid      int
	hostname string
	router   *Router
	root     *Logger
}

type Logger struct {
	factory  *Factory
	bindings Object
}

var (
	ErrMissingBindings = errors.New("missing bindings for child Pino")
	ErrNilError        = errors.New("log error must not be nil")
)

func NewFactory(config Config) *Factory {
	clock := config.Clock
	if clock == nil {
		clock = time.Now
	}
	router := config.Router
	if router == nil {
		router = NewRouter()
	}
	return &Factory{
		clock: clock, pid: config.PID, hostname: config.Hostname, router: router,
	}
}

func New() (*Factory, error) {
	hostname, err := os.Hostname()
	if err != nil {
		return nil, fmt.Errorf("get logger hostname: %w", err)
	}
	return NewFactory(Config{
		Clock: time.Now, PID: os.Getpid(), Hostname: hostname,
	}), nil
}

func (factory *Factory) Logger(option Option) (*Logger, error) {
	factory.mu.Lock()
	defer factory.mu.Unlock()
	if factory.root == nil {
		factory.root = &Logger{factory: factory}
		return factory.root, nil
	}
	var bindings Object
	switch option.Kind {
	case OptionString:
		bindings = Object{{Name: "module", Value: option.String}}
	case OptionObject:
		bindings = cloneFields(option.Fields)
	case OptionNumber:
		bindings = Object{}
	case OptionNull, OptionUndefined, "":
		return nil, ErrMissingBindings
	default:
		return nil, ErrMissingBindings
	}
	return &Logger{factory: factory, bindings: bindings}, nil
}

func (factory *Factory) GetInstance() *Logger {
	factory.mu.Lock()
	defer factory.mu.Unlock()
	return factory.root
}

func (factory *Factory) Add(destination Destination) error {
	factory.mu.Lock()
	initialized := factory.root != nil
	factory.mu.Unlock()
	if !initialized {
		return nil
	}
	return factory.router.Add(destination)
}

func (logger *Logger) Bindings() Object {
	return cloneFields(logger.bindings)
}

func (logger *Logger) Trace(message string, fields Object) error {
	return logger.Log(LevelTrace, message, fields)
}

func (logger *Logger) Debug(message string, fields Object) error {
	return logger.Log(LevelDebug, message, fields)
}

func (logger *Logger) Info(message string, fields Object) error {
	return logger.Log(LevelInfo, message, fields)
}

func (logger *Logger) Warn(message string, fields Object) error {
	return logger.Log(LevelWarn, message, fields)
}

func (logger *Logger) Error(message string, fields Object) error {
	return logger.Log(LevelError, message, fields)
}

func (logger *Logger) Fatal(message string, fields Object) error {
	return logger.Log(LevelFatal, message, fields)
}

func (logger *Logger) Log(level Level, message string, fields Object) error {
	return logger.emit(level, fields, message, true)
}

func (logger *Logger) Duration(
	level Level,
	start float64,
	message string,
	fields Object,
) error {
	if start == 0 || math.IsNaN(start) {
		start = 0
	}
	now := float64(logger.factory.clock().UnixMilli())
	durationFields := make(Object, 0, len(fields)+1)
	durationFields = append(durationFields, Field{Name: "duration", Value: now - start})
	durationFields = append(durationFields, fields...)
	return logger.emit(level, durationFields, message, true)
}

type ErrorValue struct {
	Type       string
	Message    string
	Stack      string
	StackLines []string
}

func (value *ErrorValue) SplitStack() {
	if value == nil || value.StackLines != nil {
		return
	}
	value.StackLines = strings.Split(value.Stack, "\n")
}

func (value *ErrorValue) stackValue() any {
	if value.StackLines != nil {
		return value.StackLines
	}
	return value.Stack
}

func (logger *Logger) LogError(
	level Level,
	value *ErrorValue,
	message string,
	paired bool,
) error {
	if value == nil {
		return ErrNilError
	}
	if paired {
		value.SplitStack()
	}
	fields := Object{{Name: "err", Value: Object{
		{Name: "type", Value: value.Type},
		{Name: "message", Value: value.Message},
		{Name: "stack", Value: value.stackValue()},
	}}}
	if !paired {
		message = value.Message
	}
	return logger.emit(level, fields, message, true)
}

func (logger *Logger) WriteRaw(data []byte) error {
	return logger.factory.router.WriteRaw(data)
}

func (logger *Logger) emit(
	level Level,
	fields Object,
	message any,
	hasMessage bool,
) error {
	line, err := encodeLine(lineInput{
		Level: level, Time: logger.factory.clock(), PID: logger.factory.pid,
		Hostname: logger.factory.hostname, Bindings: logger.bindings,
		Fields: fields, Message: message, HasMessage: hasMessage,
	})
	if err != nil {
		return err
	}
	return logger.factory.router.Write(level, line)
}

func cloneFields(fields Object) Object {
	return append(Object(nil), fields...)
}
