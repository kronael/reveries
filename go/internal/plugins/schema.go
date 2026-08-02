package plugins

import "fmt"

// ValidationError carries the message Yup renders for a failed field.
type ValidationError struct {
	Message string
}

func (err *ValidationError) Error() string {
	return err.Message
}

// String renders the error the way JavaScript stringifies a Yup
// ValidationError, which is how registration errors embed it.
func (err *ValidationError) String() string {
	return "ValidationError: " + err.Message
}

type fieldRule struct {
	name     string
	validate func(path string, value any) error
}

// Schema validates a decoded extension or plugin object.
//
// Yup validates fields in reverse declaration order and aborts on the first
// failure, and an object-level test outranks every field error.
type Schema struct {
	fields     []fieldRule
	objectTest func(object map[string]any) error
}

// Validate reports the first failure Yup would report. It does not return a
// cast value: neither the loader nor the registry stores Yup's cast result, so
// coercion stays unobservable.
func (schema *Schema) Validate(object map[string]any) error {
	if schema.objectTest != nil {
		if err := schema.objectTest(object); err != nil {
			return err
		}
	}

	for index := len(schema.fields) - 1; index >= 0; index-- {
		field := schema.fields[index]
		if err := field.validate(field.name, property(object, field.name)); err != nil {
			return err
		}
	}
	return nil
}

func requiredError(path string) error {
	return &ValidationError{Message: path + " is a required field"}
}

func notNullError(path string) error {
	return &ValidationError{Message: path + " cannot be null"}
}

// typeError renders Yup's type message. Yup appends the cast clause only when
// coercion actually replaced the value, so callers report that directly.
func typeError(path, expected string, value, original any, cast bool) error {
	message := fmt.Sprintf(
		"%s must be a `%s` type, but the final value was: `%s`",
		path, expected, printValue(value),
	)
	if cast {
		return &ValidationError{Message: fmt.Sprintf(
			"%s (cast from the value `%s`).", message, printValue(original),
		)}
	}
	return &ValidationError{Message: message + "."}
}

func oneOfError(path string, allowed []string) error {
	message := path + " must be one of the following values: "
	for index, value := range allowed {
		if index > 0 {
			message += ", "
		}
		message += value
	}
	return &ValidationError{Message: message}
}

func requiredString(path string, value any) error {
	if isUndefined(value) || value == nil {
		return requiredError(path)
	}
	cast, coerced := castString(value)
	text, ok := cast.(string)
	if !ok {
		return typeError(path, "string", cast, value, coerced)
	}
	if text == "" {
		return requiredError(path)
	}
	return nil
}

func requiredFunction(path string, value any) error {
	if isUndefined(value) || value == nil {
		return requiredError(path)
	}
	if !isFunction(value) {
		return &ValidationError{Message: path + " must be a function"}
	}
	return nil
}

func optionalFunction(path string, value any) error {
	if isUndefined(value) {
		return nil
	}
	if value == nil {
		return notNullError(path)
	}
	if !isFunction(value) {
		return &ValidationError{Message: path + " must be a function"}
	}
	return nil
}

func optionalArray(path string, value any) error {
	if isUndefined(value) {
		return nil
	}
	if value == nil {
		return notNullError(path)
	}
	if _, ok := value.([]any); !ok {
		return typeError(path, "array", value, value, false)
	}
	return nil
}

func optionalNumber(path string, value any) error {
	if isUndefined(value) {
		return nil
	}
	if value == nil {
		return notNullError(path)
	}
	cast, coerced := castNumber(value)
	if !isNumber(cast) {
		return typeError(path, "number", cast, value, coerced)
	}
	return nil
}

func optionalStringOneOf(allowed []string) func(string, any) error {
	return func(path string, value any) error {
		if isUndefined(value) {
			return nil
		}
		if value == nil {
			return notNullError(path)
		}
		cast, coerced := castString(value)
		text, ok := cast.(string)
		if !ok {
			return typeError(path, "string", cast, value, coerced)
		}
		for _, candidate := range allowed {
			if candidate == text {
				return nil
			}
		}
		return oneOfError(path, allowed)
	}
}

func optionalArrayOfStringOneOf(allowed []string) func(string, any) error {
	return func(path string, value any) error {
		if err := optionalArray(path, value); err != nil {
			return err
		}
		items, ok := value.([]any)
		if !ok {
			return nil
		}
		validate := optionalStringOneOf(allowed)
		for index, item := range items {
			itemPath := fmt.Sprintf("%s[%d]", path, index)
			if err := validate(itemPath, item); err != nil {
				return err
			}
		}
		return nil
	}
}

var environmentValues = []string{"server", "browser"}

var extractorPhases = []string{"meta", "raw", "file"}

// PluginSchema mirrors the TypeScript PluginSchema field order.
var PluginSchema = &Schema{fields: []fieldRule{
	{name: "name", validate: requiredString},
	{name: "version", validate: requiredString},
	{name: "requires", validate: optionalArray},
	{name: "environments", validate: optionalArrayOfStringOneOf(environmentValues)},
	{name: "initialize", validate: requiredFunction},
}}

// ExtractorSchema mirrors the TypeScript ExtractorSchema.
var ExtractorSchema = &Schema{fields: []fieldRule{
	{name: "name", validate: requiredString},
	{name: "phase", validate: optionalStringOneOf(extractorPhases)},
	{name: "create", validate: requiredFunction},
	{name: "tearDown", validate: optionalFunction},
}}

// DatabaseSchema mirrors the TypeScript DatabaseSchema.
var DatabaseSchema = &Schema{fields: []fieldRule{
	{name: "name", validate: requiredString},
	{name: "order", validate: optionalNumber},
	{name: "mapEntry", validate: requiredFunction},
}}

// QuerySchema mirrors the TypeScript QuerySchema, including its object-level
// test and that test's misspelled message.
var QuerySchema = &Schema{
	fields: []fieldRule{
		{name: "name", validate: requiredString},
		{name: "order", validate: optionalNumber},
		{name: "prepareQuery", validate: optionalFunction},
		{name: "textFn", validate: optionalFunction},
		{name: "transformRules", validate: optionalArray},
		{name: "queryHandler", validate: optionalFunction},
	},
	objectTest: func(object map[string]any) error {
		// transformRules?.length reads the length of a string as readily as
		// that of an array, so a non-empty string counts as a capability.
		rules, hasRules := jsLength(property(object, "transformRules"))
		hasOne := truthy(property(object, "prepareQuery")) ||
			truthy(property(object, "textFn")) ||
			(hasRules && rules > 0) ||
			truthy(property(object, "queryHandler"))
		if !hasOne {
			return &ValidationError{Message: "At lease on property must be set"}
		}
		return nil
	},
}
