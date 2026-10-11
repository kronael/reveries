package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

type commandInventory struct {
	Schema                 int               `json:"schema"`
	Commands               []commandContract `json:"commands"`
	DisposableOracleQuirks []string          `json:"disposableOracleQuirks"`
}

type commandContract struct {
	ID       string              `json:"id"`
	Argv     []string            `json:"argv"`
	Env      map[string]string   `json:"env"`
	Input    string              `json:"input"`
	Terminal bool                `json:"terminal"`
	Owner    string              `json:"owner"`
	Source   string              `json:"source"`
	Contract string              `json:"contract"`
	Expected *commandExpected    `json:"expected"`
	Effects  []commandSideEffect `json:"effects"`
}

type commandExpected struct {
	Exit           int      `json:"exit"`
	Stdout         string   `json:"stdout"`
	Stderr         string   `json:"stderr"`
	StdoutContains []string `json:"stdoutContains"`
	StderrContains []string `json:"stderrContains"`
}

type commandSideEffect struct {
	Path     string `json:"path"`
	State    string `json:"state"`
	Contains string `json:"contains"`
	MinBytes int64  `json:"minBytes"`
}

type fixtureInventory struct {
	Schema     int               `json:"schema"`
	Provenance fixtureProvenance `json:"provenance"`
	Files      []fixtureFile     `json:"files"`
	Tree       fixtureTree       `json:"tree"`
	Database   fixtureDatabase   `json:"database"`
}

type fixtureProvenance struct {
	Commit      string `json:"commit"`
	Description string `json:"description"`
	Sources     string `json:"sources"`
	License     string `json:"license"`
}

type fixtureFile struct {
	Path     string `json:"path"`
	Bytes    int64  `json:"bytes"`
	SHA256   string `json:"sha256"`
	Contract string `json:"contract"`
}

type fixtureTree struct {
	Path     string `json:"path"`
	Files    int    `json:"files"`
	Bytes    int64  `json:"bytes"`
	SHA256   string `json:"sha256"`
	Contract string `json:"contract"`
}

type fixtureDatabase struct {
	Entries [][2]string `json:"entries"`
}

var requiredCommandIDs = []string{
	"cast",
	"database-create",
	"database-default",
	"database-remove",
	"default-interactive",
	"export-default",
	"export-meta",
	"export-static",
	"extract",
	"fetch",
	"global-config-discovery",
	"global-config-env",
	"global-full-version",
	"global-help",
	"global-logging",
	"global-version",
	"index-create",
	"index-default",
	"index-journal-apply",
	"index-journal-remove",
	"index-stats",
	"index-update",
	"interactive",
	"plugin-create",
	"plugin-default",
	"plugin-list",
	"plugin-list-plugins",
	"plugin-ls",
	"plugin-ls-plugins",
	"plugin-plugins",
	"run-import",
	"run-init",
	"run-server",
	"serve",
	"server-alias",
	"storage-purge",
}

func TestContractCommandsExecuteEveryRow(t *testing.T) {
	repoRoot, fixturesRoot := contractRoots(t)
	inventory := readJSON[commandInventory](
		t, filepath.Join(fixturesRoot, "contracts", "commands.json"),
	)
	validateCommandInventory(t, repoRoot, inventory)

	selected := os.Getenv("CONTRACT_CASE")
	contracts := []commandContract{}
	for _, contract := range inventory.Commands {
		if selected != "" && contract.ID != selected {
			continue
		}
		contracts = append(contracts, contract)
	}
	if selected != "" && len(contracts) == 0 {
		t.Fatalf("command contract %q does not exist", selected)
	}

	binary := filepath.Join(t.TempDir(), "reveries")
	build := exec.Command(
		"go", "build", "-o", binary,
		"-ldflags", strings.Join([]string{
			"-X main.buildCommit=contract-fixture",
			"-X main.buildCreated=2026-10-11T00:00:00Z",
			"-X main.buildCreatedBy=go-contract",
		}, " "),
		".",
	)
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build reveries: %v\n%s", err, output)
	}
	for _, contract := range contracts {
		t.Run(contract.ID, func(t *testing.T) {
			prepared := prepareCommandContract(
				t, binary, repoRoot, fixturesRoot, contract,
			)
			runCommandContract(t, binary, contract, prepared)
		})
	}
}

func TestContractFixtureBytesAndDatabaseIDsArePinned(t *testing.T) {
	_, fixturesRoot := contractRoots(t)
	inventory := readJSON[fixtureInventory](
		t, filepath.Join(fixturesRoot, "contracts", "fixtures.json"),
	)
	if inventory.Schema != 1 {
		t.Fatalf("fixture inventory schema = %d, want 1", inventory.Schema)
	}
	if inventory.Provenance.Commit == "" ||
		inventory.Provenance.Description == "" ||
		inventory.Provenance.Sources == "" ||
		inventory.Provenance.License == "" {
		t.Fatal("fixture provenance is incomplete")
	}
	for _, fixture := range inventory.Files {
		assertFixtureFile(t, fixturesRoot, fixture)
	}
	assertFixtureTree(t, fixturesRoot, inventory.Tree)
	assertFixtureDatabase(t, fixturesRoot, inventory.Database)
}

func contractRoots(t *testing.T) (string, string) {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	repoRoot := filepath.Clean(filepath.Join(cwd, "../../.."))
	return repoRoot, filepath.Join(repoRoot, "tests", "fixtures")
}

func readJSON[T any](t *testing.T, path string) T {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var value T
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		t.Fatalf("decode %s: trailing data", path)
	}
	return value
}

func validateCommandInventory(
	t *testing.T,
	repoRoot string,
	inventory commandInventory,
) {
	t.Helper()
	if inventory.Schema != 1 {
		t.Fatalf("command inventory schema = %d, want 1", inventory.Schema)
	}
	if len(inventory.DisposableOracleQuirks) == 0 {
		t.Fatal("command inventory does not identify disposable oracle quirks")
	}
	ids := make([]string, 0, len(inventory.Commands))
	seen := map[string]bool{}
	for _, contract := range inventory.Commands {
		if seen[contract.ID] {
			t.Errorf("duplicate command contract %q", contract.ID)
		}
		seen[contract.ID] = true
		ids = append(ids, contract.ID)
		if contract.Owner == "" || contract.Contract != "product" {
			t.Errorf("command contract %q has incomplete ownership", contract.ID)
		}
		if _, err := os.Stat(filepath.Join(repoRoot, contract.Source)); err != nil {
			t.Errorf("command contract %q source: %v", contract.ID, err)
		}
		if contract.Expected == nil {
			t.Errorf("command contract %q has no expected result", contract.ID)
			continue
		}
		if contract.Expected.Stdout != "" &&
			len(contract.Expected.StdoutContains) != 0 {
			t.Errorf(
				"command contract %q mixes exact and partial stdout",
				contract.ID,
			)
		}
		if contract.Expected.Stderr != "" &&
			len(contract.Expected.StderrContains) != 0 {
			t.Errorf(
				"command contract %q mixes exact and partial stderr",
				contract.ID,
			)
		}
		for _, effect := range contract.Effects {
			switch effect.State {
			case "file", "directory", "absent":
			default:
				t.Errorf(
					"command contract %q has side effect state %q",
					contract.ID, effect.State,
				)
			}
		}
	}
	sort.Strings(ids)
	if !reflect.DeepEqual(ids, requiredCommandIDs) {
		t.Errorf("command contract IDs = %q, want %q", ids,
			requiredCommandIDs)
	}
}

func runCommandContract(
	t *testing.T,
	binary string,
	contract commandContract,
	prepared preparedCommandContract,
) {
	t.Helper()
	args := make([]string, len(contract.Argv))
	for index, arg := range contract.Argv {
		args[index] = expandContractValue(arg, prepared.values)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	command := contractCommand(ctx, binary, args, contract.Terminal)
	command.Dir = prepared.directory
	command.Env = contractEnvironment(prepared.environment)
	command.Stdin = strings.NewReader(expandContractValue(
		contract.Input, prepared.values,
	))
	for name, value := range contract.Env {
		command.Env = append(command.Env,
			name+"="+expandContractValue(value, prepared.values))
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Errorf("command exceeded 20 seconds: %q", args)
	}
	exit := 0
	if err != nil {
		var exitError *exec.ExitError
		if !errors.As(err, &exitError) {
			t.Fatalf("run command: %v", err)
		}
		exit = exitError.ExitCode()
	}
	want := *contract.Expected
	gotStdout := normalizeContractOutput(stdout.String(), contract.Terminal)
	gotStderr := normalizeContractOutput(stderr.String(), contract.Terminal)
	wantStdout := expandContractValue(want.Stdout, prepared.values)
	wantStderr := expandContractValue(want.Stderr, prepared.values)
	if exit != want.Exit ||
		!matchesContractOutput(
			gotStdout, wantStdout, want.StdoutContains, prepared.values,
		) ||
		!matchesContractOutput(
			gotStderr, wantStderr, want.StderrContains, prepared.values,
		) {
		t.Errorf(
			"result = exit %d, stdout %q, stderr %q; want exit %d, stdout %q, stderr %q",
			exit,
			gotStdout,
			gotStderr,
			want.Exit,
			wantStdout,
			wantStderr,
		)
	}
	assertCommandSideEffects(t, contract.Effects, prepared.values)
	if prepared.verify != nil {
		prepared.verify(t)
	}
}

func matchesContractOutput(
	got string,
	want string,
	contains []string,
	values map[string]string,
) bool {
	if len(contains) == 0 {
		return got == want
	}
	for _, part := range contains {
		if !strings.Contains(got, expandContractValue(part, values)) {
			return false
		}
	}
	return true
}

func expandContractValue(value string, values map[string]string) string {
	pairs := make([]string, 0, len(values)*2)
	for old, replacement := range values {
		pairs = append(pairs, old, replacement)
	}
	return strings.NewReplacer(pairs...).Replace(value)
}

func assertFixtureFile(
	t *testing.T,
	fixturesRoot string,
	fixture fixtureFile,
) {
	t.Helper()
	path := filepath.Join(fixturesRoot, fixture.Path)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Errorf("read fixture %s: %v", fixture.Path, err)
		return
	}
	digest := sha256.Sum256(data)
	if int64(len(data)) != fixture.Bytes ||
		hex.EncodeToString(digest[:]) != fixture.SHA256 {
		t.Errorf("fixture %s = %d bytes, %x", fixture.Path, len(data), digest)
	}
	if fixture.Contract == "" {
		t.Errorf("fixture %s has no contract class", fixture.Path)
	}
}

func assertFixtureTree(
	t *testing.T,
	fixturesRoot string,
	tree fixtureTree,
) {
	t.Helper()
	root := filepath.Join(fixturesRoot, tree.Path)
	paths := []string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk fixture tree: %v", err)
	}
	sort.Strings(paths)
	aggregate := sha256.New()
	var bytesTotal int64
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read fixture tree file: %v", err)
		}
		digest := sha256.Sum256(data)
		relative, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatalf("make fixture path relative: %v", err)
		}
		fmt.Fprintf(aggregate, "%x  %s\n", digest, filepath.ToSlash(relative))
		bytesTotal += int64(len(data))
	}
	digest := hex.EncodeToString(aggregate.Sum(nil))
	if len(paths) != tree.Files || bytesTotal != tree.Bytes ||
		digest != tree.SHA256 {
		t.Errorf("fixture tree = %d files, %d bytes, %s", len(paths),
			bytesTotal, digest)
	}
	if tree.Contract == "" {
		t.Error("fixture tree has no contract class")
	}
}

func assertFixtureDatabase(
	t *testing.T,
	fixturesRoot string,
	want fixtureDatabase,
) {
	t.Helper()
	path := filepath.Join(fixturesRoot, "gallery", "database.db")
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open fixture database: %v", err)
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		t.Fatalf("open fixture database gzip stream: %v", err)
	}
	defer reader.Close()
	var database struct {
		Data []struct {
			ID    string `json:"id"`
			Files []struct {
				Filename string `json:"filename"`
			} `json:"files"`
		} `json:"data"`
	}
	if err := json.NewDecoder(reader).Decode(&database); err != nil {
		t.Fatalf("decode fixture database: %v", err)
	}
	got := make([][2]string, len(database.Data))
	for index, entry := range database.Data {
		if len(entry.Files) == 0 {
			t.Fatalf("fixture database entry %d has no file", index)
		}
		got[index] = [2]string{entry.ID, entry.Files[0].Filename}
	}
	if !reflect.DeepEqual(got, want.Entries) {
		t.Errorf("fixture database entries = %q, want %q", got, want.Entries)
	}
}
