package fuseclient

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"

	remotehandsv1 "github.com/52756f/ai-cloud-daemon/gen/remotehands/v1"
	"github.com/52756f/ai-cloud-daemon/internal/authn"
	"github.com/52756f/ai-cloud-daemon/internal/execrunner"
	"github.com/52756f/ai-cloud-daemon/internal/fileops"
	"github.com/52756f/ai-cloud-daemon/internal/rpcserver"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

const testToken = "fuse-test-token"

// startTestServer startet den echten RemoteHandsServer gegen root, verbunden
// ueber ein In-Memory-gRPC (bufconn) - kein echter Netzwerk-Socket noetig.
func startTestServer(t *testing.T, root string) remotehandsv1.RemoteHandsClient {
	t.Helper()

	lis := bufconn.Listen(1024 * 1024)
	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(authn.UnaryInterceptor(testToken)),
		grpc.StreamInterceptor(authn.StreamInterceptor(testToken)),
	)
	srv := rpcserver.New(fileops.New(root), execrunner.New(root))
	remotehandsv1.RegisterRemoteHandsServer(grpcServer, srv)

	go func() {
		_ = grpcServer.Serve(lis)
	}()
	t.Cleanup(grpcServer.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	return remotehandsv1.NewRemoteHandsClient(conn)
}

func mountTest(t *testing.T, client remotehandsv1.RemoteHandsClient) string {
	t.Helper()
	return mountTestSubpath(t, client, "")
}

func mountTestSubpath(t *testing.T, client remotehandsv1.RemoteHandsClient, subpath string) string {
	t.Helper()
	mountpoint := t.TempDir()

	server, err := Mount(mountpoint, client, testToken, subpath)
	if err != nil {
		t.Fatalf("mount: %v", err)
	}
	t.Cleanup(func() { _ = server.Unmount() })

	return mountpoint
}

func TestMount_ReadsExistingFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	mountpoint := mountTest(t, startTestServer(t, root))

	got, err := os.ReadFile(filepath.Join(mountpoint, "hello.txt"))
	if err != nil {
		t.Fatalf("read via mount: %v", err)
	}
	if string(got) != "hello" {
		t.Fatalf("got %q, want %q", got, "hello")
	}
}

func TestMount_ScopesToSubpath(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "inside.txt"), []byte("inside"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "outside.txt"), []byte("outside"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	mountpoint := mountTestSubpath(t, startTestServer(t, root), "sub")

	got, err := os.ReadFile(filepath.Join(mountpoint, "inside.txt"))
	if err != nil {
		t.Fatalf("read via mount: %v", err)
	}
	if string(got) != "inside" {
		t.Fatalf("got %q, want %q", got, "inside")
	}

	if _, err := os.Stat(filepath.Join(mountpoint, "outside.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected outside.txt to be invisible outside the subpath, got err=%v", err)
	}
}

func TestMount_ListsDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatalf("setup: %v", err)
	}

	mountpoint := mountTest(t, startTestServer(t, root))

	entries, err := os.ReadDir(mountpoint)
	if err != nil {
		t.Fatalf("readdir via mount: %v", err)
	}

	names := map[string]bool{}
	for _, e := range entries {
		names[e.Name()] = e.IsDir()
	}
	if isDir, ok := names["a.txt"]; !ok || isDir {
		t.Fatalf("got entries %+v, want a.txt (file)", names)
	}
	if isDir, ok := names["sub"]; !ok || !isDir {
		t.Fatalf("got entries %+v, want sub (dir)", names)
	}
}

func TestMount_OverwritesExistingFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	mountpoint := mountTest(t, startTestServer(t, root))

	if err := os.WriteFile(filepath.Join(mountpoint, "hello.txt"), []byte("updated"), 0o644); err != nil {
		t.Fatalf("write via mount: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(root, "hello.txt"))
	if err != nil {
		t.Fatalf("readback from root: %v", err)
	}
	if string(got) != "updated" {
		t.Fatalf("got %q, want %q", got, "updated")
	}
}

func TestMount_RenamesFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "CLAUDE.md.tmp"), []byte("content"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	mountpoint := mountTest(t, startTestServer(t, root))

	if err := os.Rename(filepath.Join(mountpoint, "CLAUDE.md.tmp"), filepath.Join(mountpoint, "CLAUDE.md")); err != nil {
		t.Fatalf("rename via mount: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "CLAUDE.md.tmp")); !os.IsNotExist(err) {
		t.Fatalf("old path should no longer exist, stat err: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(root, "CLAUDE.md"))
	if err != nil {
		t.Fatalf("readback from root: %v", err)
	}
	if string(got) != "content" {
		t.Fatalf("got %q, want %q", got, "content")
	}
}

func TestMount_RemovesFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	mountpoint := mountTest(t, startTestServer(t, root))

	if err := os.Remove(filepath.Join(mountpoint, "a.txt")); err != nil {
		t.Fatalf("remove via mount: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("file should be gone on the real disk, stat err: %v", err)
	}
}

func TestMount_RemovesEmptyDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatalf("setup: %v", err)
	}

	mountpoint := mountTest(t, startTestServer(t, root))

	if err := os.Remove(filepath.Join(mountpoint, "sub")); err != nil {
		t.Fatalf("rmdir via mount: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "sub")); !os.IsNotExist(err) {
		t.Fatalf("directory should be gone on the real disk, stat err: %v", err)
	}
}

func TestMount_CreatesNewFile(t *testing.T) {
	root := t.TempDir()

	mountpoint := mountTest(t, startTestServer(t, root))

	if err := os.WriteFile(filepath.Join(mountpoint, "new.txt"), []byte("brand new"), 0o644); err != nil {
		t.Fatalf("write via mount: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(root, "new.txt"))
	if err != nil {
		t.Fatalf("readback from root: %v", err)
	}
	if string(got) != "brand new" {
		t.Fatalf("got %q, want %q", got, "brand new")
	}
}
