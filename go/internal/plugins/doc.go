// Package plugins ports the TypeScript plugin manager gate: extension schema
// validation, dependency resolution, and package entry resolution.
//
// Extension and plugin objects arrive as decoded JavaScript values, so
// validation reproduces Yup's observable messages instead of Go type checks.
// Plugin initialization stays out of this package: the Go port links
// extensions as compiled packages rather than importing JavaScript modules.
package plugins
