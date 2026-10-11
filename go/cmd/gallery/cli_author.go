package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	galleryplugin "github.com/reveries-gallery/reveries/go/internal/plugin"
)

func stdinInteractive() bool {
	info, err := os.Stdin.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func runPluginCreateCLI(invocation cliInvocation, runtime cliRuntime) error {
	name := stringValue(invocation.values["name"], "")
	if name == "" {
		return fmt.Errorf("plugin create requires --name")
	}
	directory, err := galleryplugin.Create(galleryplugin.CreateOptions{
		Name: name, BaseDir: stringValue(invocation.values["dir"], "plugins"),
		SourceType:   stringValue(invocation.values["sourceType"], "vanilla"),
		Environments: stringValues(invocation.values["environment"]),
		Modules:      stringValues(invocation.values["modules"]),
		Force:        boolValue(invocation.values["force"], false),
	})
	if err != nil {
		return err
	}
	kind, err := galleryplugin.ScaffoldKind(stringValue(invocation.values["sourceType"], "vanilla"))
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(runtime.out, "created %s Go plugin scaffold %s; backend JavaScript is not loaded at runtime\n", kind, directory)
	return err
}

func runInteractiveCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	if !runtime.interactive {
		return fmt.Errorf("interactive menu needs a TTY; run `gallery --help` and choose a command")
	}
	reader := bufio.NewReader(runtime.in)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := fmt.Fprint(runtime.out, "1 init\n2 import\n3 server\n4 export\n5 config\n6 debug\n7 database\n8 plugins\nq quit\n> "); err != nil {
			return err
		}
		choice, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if len(choice) == 0 && errors.Is(err, io.EOF) {
			return nil
		}
		choice = strings.TrimSpace(choice)
		if choice == "q" || choice == "quit" {
			return nil
		}
		if choice == "" {
			continue
		}
		args, ok := interactiveCommand(choice)
		if !ok {
			return fmt.Errorf("unknown menu selection %q", choice)
		}
		if choice == "1" {
			if _, err := fmt.Fprint(runtime.out, "source directory (blank cancels)> "); err != nil {
				return err
			}
			source, readErr := reader.ReadString('\n')
			if readErr != nil && !errors.Is(readErr, io.EOF) {
				return readErr
			}
			source = strings.TrimSpace(source)
			if source == "" {
				if errors.Is(readErr, io.EOF) {
					return nil
				}
				continue
			}
			args = append(args, "--source", source)
		}
		if config := stringValue(invocation.values["config"], ""); config != "" {
			args = append(args, "--config", config)
		}
		if choice == "5" {
			if err := writeInteractiveConfig(invocation, runtime); err != nil {
				return err
			}
			continue
		}
		if err := runCLI(ctx, args, runtime); err != nil {
			return err
		}
	}
}

func interactiveCommand(choice string) ([]string, bool) {
	switch choice {
	case "1":
		return []string{"run", "init"}, true
	case "2":
		return []string{"run", "import"}, true
	case "3":
		return []string{"server"}, true
	case "4":
		return []string{"export", "static"}, true
	case "5":
		return []string{"config"}, true
	case "6":
		return []string{"extract", "--concurrent", "1", "--skip", "0", "--limit", "0", "--print-entry"}, true
	case "7":
		return []string{"database", "create"}, true
	case "8":
		return []string{"plugin", "list"}, true
	default:
		return nil, false
	}
}

func writeInteractiveConfig(invocation cliInvocation, runtime cliRuntime) error {
	configFile, err := commandConfigFile(invocation, runtime, true)
	if err != nil {
		return err
	}
	config, err := readGalleryConfig(configFile, runtime.env)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(runtime.out, "expanded configuration %s:\n", configFile); err != nil {
		return err
	}
	encoder := json.NewEncoder(runtime.out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(config)
}
