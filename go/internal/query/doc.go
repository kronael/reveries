// Package query implements the HomeGallery query syntax and AST operations.
//
// Empty and whitespace-only queries intentionally return one shared mutable AST.
// This preserves the TypeScript API, including its mutation and concurrency hazard.
package query
