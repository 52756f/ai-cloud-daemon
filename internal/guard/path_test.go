package guard

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePath_RejectsParentTraversal(t *testing.T) {
	_, err := ResolvePath("/data/project", "../../etc/passwd")
	if err == nil {
		t.Fatal("expected error for path escaping root, got nil")
	}
}

func TestResolvePath_RejectsSiblingDirectoryWithSimilarPrefix(t *testing.T) {
	_, err := ResolvePath("/data/project", "../project-evil/secret")
	if err == nil {
		t.Fatal("expected error for path escaping into sibling directory, got nil")
	}
}

func TestResolvePath_AllowsValidRelativePath(t *testing.T) {
	got, err := ResolvePath("/data/project", "src/main.go")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "/data/project/src/main.go"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestResolvePath_TreatsAbsoluteLookingPathAsRelative(t *testing.T) {
	got, err := ResolvePath("/data/project", "/etc/passwd")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "/data/project/etc/passwd"
	if got != want {
		t.Fatalf("got %q, want %q — absolute-looking path must stay inside root", got, want)
	}
}

func TestResolvePath_RejectsSymlinkedDirectoryEscapingRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()

	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatalf("setup: %v", err)
	}

	_, err := ResolvePath(root, "escape/secret.txt")
	if err == nil {
		t.Fatal("expected error for path escaping root through a symlinked directory, got nil")
	}
}

func TestResolvePath_RejectsSymlinkedFileEscapingRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	target := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(target, []byte("secret"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := os.Symlink(target, filepath.Join(root, "escape.txt")); err != nil {
		t.Fatalf("setup: %v", err)
	}

	_, err := ResolvePath(root, "escape.txt")
	if err == nil {
		t.Fatal("expected error for a symlink pointing outside root, got nil")
	}
}

func TestResolvePath_AllowsChildWhenRootIsFilesystemRoot(t *testing.T) {
	got, err := ResolvePath("/", "etc")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "/etc"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestResolvePath_AllowsSymlinkWithinRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "real"), 0o755); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "link")); err != nil {
		t.Fatalf("setup: %v", err)
	}

	got, err := ResolvePath(root, "link/file.txt")
	if err != nil {
		t.Fatalf("unexpected error for a symlink that stays within root: %v", err)
	}
	want := filepath.Join(root, "link/file.txt")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
