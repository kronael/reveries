package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

var schema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	file, err := FindAsset("reveries.config.schema.json")
	if err != nil {
		return nil, err
	}
	return jsonschema.NewCompiler().Compile(file)
})

// ValidateSchema checks a configuration as written in its file.
func ValidateSchema(config map[string]any) error {
	compiled, err := schema()
	if err != nil {
		return fmt.Errorf("load gallery configuration schema: %w", err)
	}
	if err := compiled.Validate(config); err != nil {
		return fmt.Errorf("configuration does not match reveries.config.schema.json: %w", err)
	}
	return nil
}

// FindAsset finds a file shipped with the program, above the executable or the
// working directory.
func FindAsset(name string) (string, error) {
	roots := []string{}
	if executable, err := os.Executable(); err == nil {
		roots = append(roots, filepath.Dir(executable))
	}
	if workingDir, err := os.Getwd(); err == nil {
		roots = append(roots, workingDir)
	}
	seen := map[string]bool{}
	for _, root := range roots {
		for range 8 {
			candidate := filepath.Join(root, name)
			if !seen[candidate] {
				seen[candidate] = true
				if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
					return candidate, nil
				}
			}
			parent := filepath.Dir(root)
			if parent == root {
				break
			}
			root = parent
		}
	}
	return "", fmt.Errorf("%s was not found from the executable or working directory", name)
}
