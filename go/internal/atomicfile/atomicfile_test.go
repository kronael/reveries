package atomicfile

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestCreateFollowsTheUmaskForANewTarget(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	target := filepath.Join(t.TempDir(), "new.db")
	file, err := Create(target, ".new-")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close() //nolint:errcheck
	info, err := file.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("new file mode = %v, want 0644 under umask 022", info.Mode().Perm())
	}
}

func TestCreateKeepsTheModeOfAnExistingTarget(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	target := filepath.Join(t.TempDir(), "old.db")
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o640); err != nil {
		t.Fatal(err)
	}
	file, err := Create(target, ".old-")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close() //nolint:errcheck
	info, err := file.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %v, want the target's 0640", info.Mode().Perm())
	}
}

func TestCreateClearsTheWorldWriteBitOfAnExistingTarget(t *testing.T) {
	target := filepath.Join(t.TempDir(), "old.db")
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o666); err != nil {
		t.Fatal(err)
	}
	file, err := Create(target, ".old-")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close() //nolint:errcheck
	info, err := file.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o664 {
		t.Fatalf("mode = %v, want 0664 for a 0666 target", info.Mode().Perm())
	}
}

func TestCreateMakesATemporaryBesideTheTarget(t *testing.T) {
	dir := t.TempDir()
	first, err := Create(filepath.Join(dir, "a.db"), ".a-")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close() //nolint:errcheck
	second, err := Create(filepath.Join(dir, "a.db"), ".a-")
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close() //nolint:errcheck
	if first.Name() == second.Name() ||
		filepath.Dir(first.Name()) != dir ||
		!strings.HasPrefix(filepath.Base(first.Name()), ".a-") {
		t.Fatalf("temporaries %q and %q", first.Name(), second.Name())
	}
}
