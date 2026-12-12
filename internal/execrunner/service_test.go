package execrunner

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestService_Run_CapturesStdoutAndExitCode(t *testing.T) {
	root := t.TempDir()
	svc := New(root)

	var stdout bytes.Buffer
	result, err := svc.Run(Request{
		WorkingDir: ".",
		Argv:       []string{"echo", "hello"},
	}, func(p []byte) { stdout.Write(p) }, func(p []byte) {})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.ExitCode != 0 {
		t.Fatalf("got exit code %d, want 0", result.ExitCode)
	}
	if got := stdout.String(); got != "hello\n" {
		t.Fatalf("got stdout %q, want %q", got, "hello\n")
	}
}

func TestService_Run_ReportsNonZeroExitCodeAsResultNotError(t *testing.T) {
	root := t.TempDir()
	svc := New(root)

	result, err := svc.Run(Request{
		WorkingDir: ".",
		Argv:       []string{"sh", "-c", "exit 3"},
	}, func(p []byte) {}, func(p []byte) {})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.ExitCode != 3 {
		t.Fatalf("got exit code %d, want 3", result.ExitCode)
	}
}

func TestService_Run_RejectsEscapingWorkingDir(t *testing.T) {
	root := t.TempDir()
	svc := New(root)

	_, err := svc.Run(Request{
		WorkingDir: "../../etc",
		Argv:       []string{"ls"},
	}, func(p []byte) {}, func(p []byte) {})

	if err == nil {
		t.Fatal("expected error for working dir escaping root, got nil")
	}
}

func TestService_Run_UsesResolvedWorkingDir(t *testing.T) {
	root := t.TempDir()
	svc := New(root)

	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatalf("setup: %v", err)
	}

	var stdout bytes.Buffer
	_, err := svc.Run(Request{
		WorkingDir: "sub",
		Argv:       []string{"pwd"},
	}, func(p []byte) { stdout.Write(p) }, func(p []byte) {})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := filepath.Join(root, "sub") + "\n"
	if stdout.String() != want {
		t.Fatalf("got pwd output %q, want %q", stdout.String(), want)
	}
}
