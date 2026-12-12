package guard

import "testing"

func TestValidateExec_RejectsEmptyArgv(t *testing.T) {
	_, err := ValidateExec(ExecRequest{
		Root:       "/data/project",
		WorkingDir: ".",
		Argv:       nil,
	})
	if err == nil {
		t.Fatal("expected error for empty argv, got nil")
	}
}

func TestValidateExec_ResolvesWorkingDirWithinRoot(t *testing.T) {
	got, err := ValidateExec(ExecRequest{
		Root:       "/data/project",
		WorkingDir: "src",
		Argv:       []string{"npm", "install"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "/data/project/src"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestValidateExec_RejectsWorkingDirEscapingRoot(t *testing.T) {
	_, err := ValidateExec(ExecRequest{
		Root:       "/data/project",
		WorkingDir: "../../etc",
		Argv:       []string{"ls"},
	})
	if err == nil {
		t.Fatal("expected error for working dir escaping root, got nil")
	}
}
