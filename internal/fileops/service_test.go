package fileops

import (
	"os"
	"path/filepath"
	"testing"
)

func TestService_ReadFile_ReturnsFileContents(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("hi there"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	svc := New(root)
	got, err := svc.ReadFile("hello.txt")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(got) != "hi there" {
		t.Fatalf("got %q, want %q", got, "hi there")
	}
}

func TestService_ReadFile_ReturnsErrorForMissingFile(t *testing.T) {
	root := t.TempDir()
	svc := New(root)

	_, err := svc.ReadFile("does-not-exist.txt")
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}

func TestService_ReadFile_RejectsPathEscapingRoot(t *testing.T) {
	root := t.TempDir()
	svc := New(root)

	_, err := svc.ReadFile("../../etc/passwd")
	if err == nil {
		t.Fatal("expected error for path escaping root, got nil")
	}
}

func TestService_WriteFile_CreatesFileWithContent(t *testing.T) {
	root := t.TempDir()
	svc := New(root)

	if err := svc.WriteFile("notes/todo.txt", []byte("buy milk")); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, err := svc.ReadFile("notes/todo.txt")
	if err != nil {
		t.Fatalf("readback failed: %v", err)
	}
	if string(got) != "buy milk" {
		t.Fatalf("got %q, want %q", got, "buy milk")
	}
}

func TestService_WriteFile_RejectsPathEscapingRoot(t *testing.T) {
	root := t.TempDir()
	svc := New(root)

	err := svc.WriteFile("../../etc/passwd", []byte("pwned"))
	if err == nil {
		t.Fatal("expected error for path escaping root, got nil")
	}
}

func TestService_ListDir_ReturnsFilesAndDirectories(t *testing.T) {
	root := t.TempDir()
	svc := New(root)

	if err := svc.WriteFile("a.txt", []byte("x")); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatalf("setup: %v", err)
	}

	entries, err := svc.ListDir(".")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	byName := map[string]DirEntry{}
	for _, e := range entries {
		byName[e.Name] = e
	}

	if len(entries) != 2 {
		t.Fatalf("got %d entries, want 2: %+v", len(entries), entries)
	}
	if byName["a.txt"].IsDir {
		t.Fatal("a.txt should not be a directory")
	}
	if !byName["sub"].IsDir {
		t.Fatal("sub should be a directory")
	}
}

func TestService_Stat_ReportsExistingFile(t *testing.T) {
	root := t.TempDir()
	svc := New(root)

	if err := svc.WriteFile("a.txt", []byte("hello")); err != nil {
		t.Fatalf("setup: %v", err)
	}

	info, err := svc.Stat("a.txt")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !info.Exists {
		t.Fatal("expected Exists=true")
	}
	if info.IsDir {
		t.Fatal("a.txt should not be reported as a directory")
	}
	if info.Size != 5 {
		t.Fatalf("got size %d, want 5", info.Size)
	}
}

func TestService_Stat_ReportsMissingFileAsNotExists(t *testing.T) {
	root := t.TempDir()
	svc := New(root)

	info, err := svc.Stat("does-not-exist.txt")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Exists {
		t.Fatal("expected Exists=false for missing file")
	}
}

func TestService_Rename_MovesFileWithinRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "CLAUDE.md.tmp"), []byte("content"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}
	svc := New(root)

	if err := svc.Rename("CLAUDE.md.tmp", "CLAUDE.md"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "CLAUDE.md.tmp")); !os.IsNotExist(err) {
		t.Fatalf("old path should no longer exist, stat err: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(root, "CLAUDE.md"))
	if err != nil {
		t.Fatalf("new path readback: %v", err)
	}
	if string(got) != "content" {
		t.Fatalf("got %q, want %q", got, "content")
	}
}

func TestService_Remove_DeletesFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}
	svc := New(root)

	if err := svc.Remove("a.txt"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("file should be gone, stat err: %v", err)
	}
}

func TestService_Remove_DeletesEmptyDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatalf("setup: %v", err)
	}
	svc := New(root)

	if err := svc.Remove("sub"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "sub")); !os.IsNotExist(err) {
		t.Fatalf("directory should be gone, stat err: %v", err)
	}
}

func TestService_Remove_RejectsPathEscapingRoot(t *testing.T) {
	root := t.TempDir()
	svc := New(root)

	err := svc.Remove("../escape.txt")
	if err == nil {
		t.Fatal("expected error for path escaping root, got nil")
	}
}

func TestService_Rename_RejectsNewPathEscapingRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}
	svc := New(root)

	err := svc.Rename("a.txt", "../escape.txt")
	if err == nil {
		t.Fatal("expected error for new path escaping root, got nil")
	}
}
