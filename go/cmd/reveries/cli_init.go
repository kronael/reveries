package main

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kronael/reveries/go/internal/atomicfile"
)

func runInit(args []string, runtime cliRuntime) error {
	flags := newFlagSet("reveries run init", runtime.out)
	var configFile string
	var force bool
	var sources stringSliceFlag
	flags.StringVar(&configFile, "config", "", "Configuration file")
	flags.Var(&sources, "source", "Source directory")
	flags.BoolVar(&force, "force", false, "Overwrite an existing configuration file")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if len(sources) == 0 {
		return fmt.Errorf("run init needs at least one --source")
	}
	configFile = cmp.Or(configFile, runtime.env["REVERIES_CONFIG"])
	if configFile == "" {
		configFile = filepath.Join(
			galleryConfigDir(runtime), "reveries.config.yml",
		)
	}
	if filepath.Ext(configFile) != ".yml" && filepath.Ext(configFile) != ".yaml" {
		return fmt.Errorf(
			"unsupported configuration extension for %s; use .yml or .yaml",
			configFile,
		)
	}
	if _, err := os.Stat(configFile); err == nil {
		if !force {
			return fmt.Errorf(
				"configuration file %s exists; use --force to overwrite",
				configFile,
			)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect configuration %s: %w", configFile, err)
	}

	templateFile, err := findConfigTemplate(runtime)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(templateFile)
	if err != nil {
		return fmt.Errorf("read configuration template %s: %w", templateFile, err)
	}
	configured, err := setInitialSources(string(data), sources)
	if err != nil {
		return err
	}
	if err := atomicfile.WriteFile(configFile, []byte(configured), 0o644); err != nil {
		return fmt.Errorf("write configuration %s: %w", configFile, err)
	}
	_, err = fmt.Fprintf(runtime.out, "initialized configuration %s\n", configFile)
	return err
}

func findConfigTemplate(runtime cliRuntime) (string, error) {
	const name = "reveries.config-example.yml"
	candidates := []string{
		filepath.Join(runtime.galleryDir, name),
		filepath.Join(filepath.Dir(runtime.galleryDir), name),
		filepath.Join(filepath.Dir(filepath.Dir(runtime.galleryDir)), name),
		filepath.Join(runtime.workingDir, name),
	}
	seen := map[string]bool{}
	for _, candidate := range candidates {
		candidate = filepath.Clean(candidate)
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		info, err := os.Stat(candidate)
		if err == nil && info.Mode().IsRegular() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf(
		"configuration template %s was not found beside the executable or in the project root",
		name,
	)
}

func galleryConfigDir(runtime cliRuntime) string {
	if dir := runtime.env["REVERIES_CONFIG_DIR"]; dir != "" {
		return dir
	}
	return filepath.Join(runtime.homeDir, ".config", "reveries")
}

func setInitialSources(data string, sources []string) (string, error) {
	lines := strings.Split(data, "\n")
	start := -1
	for index, line := range lines {
		if line == "sources:" || line == "#sources:" {
			start = index
			break
		}
	}
	if start < 0 {
		return "", fmt.Errorf("source marker is absent from configuration template")
	}
	end := start + 1
	for end < len(lines) {
		line := lines[end]
		if line != "" && line[0] != ' ' && line[0] != '\t' {
			break
		}
		end++
	}
	replacement := []string{"sources:"}
	for _, source := range sources {
		replacement = append(replacement, "  - dir: "+yamlSingleQuote(source))
	}
	result := append([]string{}, lines[:start]...)
	result = append(result, replacement...)
	result = append(result, lines[end:]...)
	return strings.Join(result, "\n"), nil
}

func yamlSingleQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func stringValues(value any) []string {
	values, ok := value.([]any)
	if !ok {
		if text, ok := value.(string); ok {
			return []string{text}
		}
		return nil
	}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if text, ok := value.(string); ok {
			result = append(result, text)
		}
	}
	return result
}
