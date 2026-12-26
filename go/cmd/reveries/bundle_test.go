package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRepeatedBundlesContainOnlyCurrentAssets(t *testing.T) {
	project, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for _, dir := range []string{"go/cmd", "go/internal"} {
		copyTree(t, filepath.Join(project, dir), filepath.Join(root, dir))
	}
	for _, name := range []string{
		"go/go.mod", "go/go.sum", "scripts/bundle.sh",
		"reveries.config.schema.json", "reveries.config-example.yml",
		"LICENSE", "NOTICE", "licenses/homegallery-MIT.txt",
	} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, readBytes(t, filepath.Join(project, name)),
			0o644); err != nil {
			t.Fatal(err)
		}
	}
	public := filepath.Join(root, "packages/webapp/dist")
	if err := os.MkdirAll(filepath.Join(public, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, asset := range []string{"old-hash.js", "current-hash.js"} {
		if asset == "current-hash.js" {
			if err := os.Remove(filepath.Join(public, "assets/old-hash.js")); err != nil {
				t.Fatal(err)
			}
		}
		for name, content := range map[string]string{
			"index.html":      "<script src=\"assets/" + asset + "\"></script>",
			"assets/" + asset: "console.log('bundle')",
		} {
			if err := os.WriteFile(filepath.Join(public, name),
				[]byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
		command := exec.CommandContext(ctx, "bash", "scripts/bundle.sh")
		command.Dir = root
		command.Env = append(withoutEnvironment(os.Environ(), "GOROOT"),
			"BUILD_COMMIT=0000000000000000000000000000000000000000",
			"BUILD_CREATED=2026-10-25T00:00:00Z")
		output, err := command.CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("bundle %s: %v\n%s", asset, err, output)
		}
		archive, err := os.Open(filepath.Join(root, "dist/reveries-linux-amd64.tar.gz"))
		if err != nil {
			t.Fatal(err)
		}
		compressed, err := gzip.NewReader(archive)
		if err != nil {
			archive.Close()
			t.Fatal(err)
		}
		reader := tar.NewReader(compressed)
		var files []string
		for {
			header, err := reader.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			name := strings.TrimPrefix(header.Name, "reveries-linux-amd64/public/")
			if name != header.Name && header.Typeflag == tar.TypeReg {
				files = append(files, name)
			}
		}
		compressed.Close()
		archive.Close()
		slices.Sort(files)
		if !slices.Equal(files, []string{"assets/" + asset, "index.html"}) {
			t.Fatalf("bundle %s public files = %v", asset, files)
		}
	}
}

func copyTree(t *testing.T, source, target string) {
	t.Helper()
	err := filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		destination := filepath.Join(target, relative)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, data, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
}
