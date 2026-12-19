package rpcserver

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	remotehandsv1 "github.com/52756f/ai-cloud-daemon/gen/remotehands/v1"
	"github.com/52756f/ai-cloud-daemon/internal/execrunner"
	"github.com/52756f/ai-cloud-daemon/internal/fileops"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// fakeExecStream implementiert grpc.ServerStreamingServer[ExecOutput]
// minimal genug, um ExecCommand ohne echten Netzwerk-Server zu testen.
type fakeExecStream struct {
	grpc.ServerStream
	sent []*remotehandsv1.ExecOutput
}

func (f *fakeExecStream) Send(out *remotehandsv1.ExecOutput) error {
	f.sent = append(f.sent, out)
	return nil
}

// failFirstSendExecStream laesst den ersten Send fehlschlagen (z.B. Client
// getrennt waehrend stdout gestreamt wird), alle weiteren gelingen - prueft,
// dass ein fehlgeschlagener Zwischen-Send nicht stillschweigend verschluckt
// wird.
type failFirstSendExecStream struct {
	grpc.ServerStream
	calls int
}

func (f *failFirstSendExecStream) Send(*remotehandsv1.ExecOutput) error {
	f.calls++
	if f.calls == 1 {
		return errors.New("send failed")
	}
	return nil
}

// fakeReadStream implementiert grpc.ServerStreamingServer[ReadFileChunk].
type fakeReadStream struct {
	grpc.ServerStream
	sent []*remotehandsv1.ReadFileChunk
}

func (f *fakeReadStream) Send(c *remotehandsv1.ReadFileChunk) error {
	f.sent = append(f.sent, c)
	return nil
}

// fakeWriteStream implementiert
// grpc.ClientStreamingServer[WriteFileChunk, WriteFileResponse].
type fakeWriteStream struct {
	grpc.ServerStream
	chunks []*remotehandsv1.WriteFileChunk
	idx    int
	resp   *remotehandsv1.WriteFileResponse
}

func (f *fakeWriteStream) Recv() (*remotehandsv1.WriteFileChunk, error) {
	if f.idx >= len(f.chunks) {
		return nil, io.EOF
	}
	c := f.chunks[f.idx]
	f.idx++
	return c, nil
}

func (f *fakeWriteStream) SendAndClose(resp *remotehandsv1.WriteFileResponse) error {
	f.resp = resp
	return nil
}

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	root := t.TempDir()
	return New(fileops.New(root), execrunner.New(root)), root
}

func TestServer_Stat_ReturnsExistingFileMetadata(t *testing.T) {
	srv, root := newTestServer(t)
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	resp, err := srv.Stat(context.Background(), &remotehandsv1.StatRequest{Path: "a.txt"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !resp.Exists {
		t.Fatal("expected Exists=true")
	}
	if resp.Size != 5 {
		t.Fatalf("got size %d, want 5", resp.Size)
	}
}

func TestServer_Stat_RejectsPathEscapingRootAsInvalidArgument(t *testing.T) {
	srv, _ := newTestServer(t)

	_, err := srv.Stat(context.Background(), &remotehandsv1.StatRequest{Path: "../../etc/passwd"})
	if err == nil {
		t.Fatal("expected error for path escaping root, got nil")
	}
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("got code %v, want InvalidArgument", status.Code(err))
	}
}

func TestServer_ListDir_ReturnsEntries(t *testing.T) {
	srv, root := newTestServer(t)
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	resp, err := srv.ListDir(context.Background(), &remotehandsv1.ListDirRequest{Path: "."})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Entries) != 1 || resp.Entries[0].Name != "a.txt" {
		t.Fatalf("got entries %+v, want one entry named a.txt", resp.Entries)
	}
}

func TestServer_ExecCommand_StreamsStdoutThenExit(t *testing.T) {
	srv, _ := newTestServer(t)
	stream := &fakeExecStream{}

	err := srv.ExecCommand(&remotehandsv1.ExecCommandRequest{
		WorkingDir: ".",
		Argv:       []string{"echo", "hi"},
	}, stream)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(stream.sent) != 2 {
		t.Fatalf("got %d messages, want 2 (stdout + exit): %+v", len(stream.sent), stream.sent)
	}

	stdout, ok := stream.sent[0].Chunk.(*remotehandsv1.ExecOutput_StdoutChunk)
	if !ok || string(stdout.StdoutChunk) != "hi\n" {
		t.Fatalf("got first message %+v, want stdout chunk %q", stream.sent[0], "hi\n")
	}

	exit, ok := stream.sent[1].Chunk.(*remotehandsv1.ExecOutput_Exit)
	if !ok || exit.Exit.Code != 0 {
		t.Fatalf("got second message %+v, want exit code 0", stream.sent[1])
	}
}

func TestServer_ExecCommand_ReturnsErrorWhenStdoutSendFails(t *testing.T) {
	srv, _ := newTestServer(t)
	stream := &failFirstSendExecStream{}

	err := srv.ExecCommand(&remotehandsv1.ExecCommandRequest{
		WorkingDir: ".",
		Argv:       []string{"echo", "hi"},
	}, stream)
	if err == nil {
		t.Fatal("expected error when the stdout Send fails, got nil")
	}
}

func TestServer_ReadFile_StreamsFileContents(t *testing.T) {
	srv, root := newTestServer(t)
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	stream := &fakeReadStream{}
	if err := srv.ReadFile(&remotehandsv1.ReadFileRequest{Path: "a.txt"}, stream); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var got []byte
	for _, c := range stream.sent {
		got = append(got, c.Data...)
	}
	if string(got) != "hello" {
		t.Fatalf("got %q, want %q", got, "hello")
	}
}

// Das Gegenstueck des Write-Bugs: ReadFile schickte den kompletten Inhalt
// bisher immer in EINER Nachricht - fuer Dateien ueber dem Standard-Limit
// von 4MB (grpc-go MaxRecvMsgSize) wuerde das beim Client scheitern.
func TestServer_ReadFile_SplitsLargeFilesIntoMultipleChunks(t *testing.T) {
	srv, root := newTestServer(t)
	payload := make([]byte, 3*1024*1024)
	for i := range payload {
		payload[i] = byte(i)
	}
	if err := os.WriteFile(filepath.Join(root, "big.bin"), payload, 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	stream := &fakeReadStream{}
	if err := srv.ReadFile(&remotehandsv1.ReadFileRequest{Path: "big.bin"}, stream); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(stream.sent) < 2 {
		t.Fatalf("expected ReadFile to split a %d byte file into multiple chunks, got %d chunk(s)", len(payload), len(stream.sent))
	}

	var got []byte
	for _, c := range stream.sent {
		got = append(got, c.Data...)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("content mismatch after reassembling %d chunks", len(stream.sent))
	}
}

func TestServer_WriteFile_AssemblesChunksAndWritesFile(t *testing.T) {
	srv, root := newTestServer(t)

	stream := &fakeWriteStream{chunks: []*remotehandsv1.WriteFileChunk{
		{Path: "notes/todo.txt", Offset: 0, Data: []byte("buy ")},
		{Path: "notes/todo.txt", Offset: 4, Data: []byte("milk"), Final: true},
	}}

	if err := srv.WriteFile(stream); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if stream.resp == nil || stream.resp.BytesWritten != 8 {
		t.Fatalf("got response %+v, want BytesWritten=8", stream.resp)
	}

	got, err := os.ReadFile(filepath.Join(root, "notes/todo.txt"))
	if err != nil {
		t.Fatalf("readback failed: %v", err)
	}
	if string(got) != "buy milk" {
		t.Fatalf("got file content %q, want %q", got, "buy milk")
	}
}

func TestServer_Rename_MovesFile(t *testing.T) {
	srv, root := newTestServer(t)
	if err := os.WriteFile(filepath.Join(root, "CLAUDE.md.tmp"), []byte("content"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	_, err := srv.Rename(context.Background(), &remotehandsv1.RenameRequest{OldPath: "CLAUDE.md.tmp", NewPath: "CLAUDE.md"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(root, "CLAUDE.md"))
	if err != nil {
		t.Fatalf("readback: %v", err)
	}
	if string(got) != "content" {
		t.Fatalf("got %q, want %q", got, "content")
	}
}

func TestServer_Remove_DeletesFile(t *testing.T) {
	srv, root := newTestServer(t)
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	_, err := srv.Remove(context.Background(), &remotehandsv1.RemoveRequest{Path: "a.txt"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("file should be gone, stat err: %v", err)
	}
}
