// Package rpcserver ist die duenne gRPC-Transportschicht von Remote
// Hands. Enthaelt selbst keine Geschaeftslogik - uebersetzt nur zwischen
// Protobuf-Nachrichten und den Core-Services fileops/execrunner.
package rpcserver

import (
	"bytes"
	"context"
	"io"

	remotehandsv1 "github.com/52756f/ai-cloud-daemon/gen/remotehands/v1"
	"github.com/52756f/ai-cloud-daemon/internal/execrunner"
	"github.com/52756f/ai-cloud-daemon/internal/fileops"
	"google.golang.org/grpc"
)

// Server implementiert remotehandsv1.RemoteHandsServer.
type Server struct {
	remotehandsv1.UnimplementedRemoteHandsServer
	fileops *fileops.Service
	exec    *execrunner.Service
}

// New erstellt einen Server, der Anfragen an die uebergebenen Core-Services
// delegiert.
func New(fo *fileops.Service, ex *execrunner.Service) *Server {
	return &Server{fileops: fo, exec: ex}
}

// ListDir listet ein Verzeichnis relativ zur Projekt-Wurzel.
func (s *Server) ListDir(ctx context.Context, req *remotehandsv1.ListDirRequest) (*remotehandsv1.ListDirResponse, error) {
	entries, err := s.fileops.ListDir(req.Path)
	if err != nil {
		return nil, toStatus(err)
	}

	resp := &remotehandsv1.ListDirResponse{Entries: make([]*remotehandsv1.DirEntry, 0, len(entries))}
	for _, e := range entries {
		resp.Entries = append(resp.Entries, &remotehandsv1.DirEntry{
			Name:        e.Name,
			IsDir:       e.IsDir,
			Size:        e.Size,
			Mode:        e.Mode,
			ModTimeUnix: e.ModTimeUnix,
		})
	}

	return resp, nil
}

// ExecCommand fuehrt einen Befehl aus und streamt stdout/stderr, gefolgt
// vom Exit-Code als letzter Nachricht.
func (s *Server) ExecCommand(req *remotehandsv1.ExecCommandRequest, stream grpc.ServerStreamingServer[remotehandsv1.ExecOutput]) error {
	var sendErr error

	result, err := s.exec.Run(execrunner.Request{
		WorkingDir: req.WorkingDir,
		Argv:       req.Argv,
		Env:        req.Env,
	}, func(p []byte) {
		if sendErr != nil {
			return
		}
		sendErr = stream.Send(&remotehandsv1.ExecOutput{
			Chunk: &remotehandsv1.ExecOutput_StdoutChunk{StdoutChunk: append([]byte(nil), p...)},
		})
	}, func(p []byte) {
		if sendErr != nil {
			return
		}
		sendErr = stream.Send(&remotehandsv1.ExecOutput{
			Chunk: &remotehandsv1.ExecOutput_StderrChunk{StderrChunk: append([]byte(nil), p...)},
		})
	})
	if sendErr != nil {
		return toStatus(sendErr)
	}
	if err != nil {
		return toStatus(err)
	}

	return stream.Send(&remotehandsv1.ExecOutput{
		Chunk: &remotehandsv1.ExecOutput_Exit{Exit: &remotehandsv1.ExecExit{Code: int32(result.ExitCode)}},
	})
}

// ReadFile liest eine Datei und streamt sie als einen Chunk. Aufteilung in
// mehrere Chunks fuer sehr grosse Dateien ist noch nicht noetig - kommt,
// wenn ein konkreter Fall das verlangt.
// readChunkSize haelt jede einzelne gRPC-Nachricht deutlich unter dem
// Standard-Limit von 4MB (grpc-go MaxRecvMsgSize) - vorher wurde der
// komplette Dateiinhalt in EINER Nachricht geschickt, was beim Client
// fuer jede Datei ueber ~4MB scheitern wuerde.
const readChunkSize = 1 << 20

func (s *Server) ReadFile(req *remotehandsv1.ReadFileRequest, stream grpc.ServerStreamingServer[remotehandsv1.ReadFileChunk]) error {
	data, err := s.fileops.ReadFile(req.Path)
	if err != nil {
		return toStatus(err)
	}

	if len(data) == 0 {
		return stream.Send(&remotehandsv1.ReadFileChunk{})
	}
	for off := 0; off < len(data); off += readChunkSize {
		end := off + readChunkSize
		if end > len(data) {
			end = len(data)
		}
		if err := stream.Send(&remotehandsv1.ReadFileChunk{Data: data[off:end]}); err != nil {
			return err
		}
	}
	return nil
}

// WriteFile sammelt die eingehenden Chunks ein und schreibt die Datei erst
// nach dem letzten Chunk. Offset wird in v1 nicht ausgewertet - Chunks
// muessen in Reihenfolge ankommen.
func (s *Server) WriteFile(stream grpc.ClientStreamingServer[remotehandsv1.WriteFileChunk, remotehandsv1.WriteFileResponse]) error {
	var path string
	var buf bytes.Buffer

	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return toStatus(err)
		}
		if path == "" {
			path = chunk.Path
		}
		buf.Write(chunk.Data)
	}

	if err := s.fileops.WriteFile(path, buf.Bytes()); err != nil {
		return toStatus(err)
	}

	return stream.SendAndClose(&remotehandsv1.WriteFileResponse{BytesWritten: int64(buf.Len())})
}

// Rename benennt eine Datei innerhalb der Projekt-Wurzel um - noetig fuer
// atomare Writes per Temp-Datei+Rename.
func (s *Server) Rename(ctx context.Context, req *remotehandsv1.RenameRequest) (*remotehandsv1.RenameResponse, error) {
	if err := s.fileops.Rename(req.OldPath, req.NewPath); err != nil {
		return nil, toStatus(err)
	}
	return &remotehandsv1.RenameResponse{}, nil
}

// Remove loescht eine Datei oder ein leeres Verzeichnis.
func (s *Server) Remove(ctx context.Context, req *remotehandsv1.RemoveRequest) (*remotehandsv1.RemoveResponse, error) {
	if err := s.fileops.Remove(req.Path); err != nil {
		return nil, toStatus(err)
	}
	return &remotehandsv1.RemoveResponse{}, nil
}

// Stat liefert Metadaten zu einem Pfad.
func (s *Server) Stat(ctx context.Context, req *remotehandsv1.StatRequest) (*remotehandsv1.StatResponse, error) {
	info, err := s.fileops.Stat(req.Path)
	if err != nil {
		return nil, toStatus(err)
	}

	return &remotehandsv1.StatResponse{
		Exists:      info.Exists,
		IsDir:       info.IsDir,
		Size:        info.Size,
		Mode:        info.Mode,
		ModTimeUnix: info.ModTimeUnix,
	}, nil
}
