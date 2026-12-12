package guard

import "testing"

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
