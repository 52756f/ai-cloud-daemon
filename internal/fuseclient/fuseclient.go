// Package fuseclient mountet einen Remote-Hands-Knoten als lokales
// Dateisystem (PC-seitig), damit normale Read/Write/Edit/Glob-Werkzeuge
// unveraendert funktionieren. Befehlsausfuehrung laeuft NICHT ueber den
// Mount, sondern ueber den separaten Exec-Kanal des Daemons.
package fuseclient

import (
	"context"
	"io"
	"syscall"

	remotehandsv1 "github.com/52756f/ai-cloud-daemon/gen/remotehands/v1"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
	"google.golang.org/grpc/metadata"
)

// Mount baut unter mountpoint ein FUSE-Dateisystem auf, das Lese-/
// Schreibzugriffe auf client gegen den Remote-Hands-Knoten abbildet. token
// wird bei jedem Aufruf als Auth-Metadata mitgeschickt.
func Mount(mountpoint string, client remotehandsv1.RemoteHandsClient, token string, subpath string) (*fuse.Server, error) {
	root := &node{rfs: &remoteFS{client: client, token: token}, path: subpath}
	return fs.Mount(mountpoint, root, &fs.Options{})
}

// remoteFS buendelt den gRPC-Client und das Auth-Token fuer alle Nodes.
type remoteFS struct {
	client remotehandsv1.RemoteHandsClient
	token  string
}

func (r *remoteFS) ctx() context.Context {
	return metadata.AppendToOutgoingContext(context.Background(), "x-remote-hands-token", r.token)
}

func (r *remoteFS) readFull(path string) ([]byte, error) {
	stream, err := r.client.ReadFile(r.ctx(), &remotehandsv1.ReadFileRequest{Path: path})
	if err != nil {
		return nil, err
	}

	var data []byte
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		data = append(data, chunk.Data...)
	}
	return data, nil
}

// writeChunkSize haelt jede einzelne gRPC-Nachricht deutlich unter dem
// Standard-Limit von 4MB (grpc-go MaxRecvMsgSize) - vorher wurde der
// komplette Dateiinhalt in EINER Nachricht geschickt, was jede Datei
// ueber ~4MB unabhaengig von der Puffer-Logik in Write() zum Scheitern
// brachte.
const writeChunkSize = 1 << 20

func (r *remoteFS) writeFull(path string, data []byte) error {
	stream, err := r.client.WriteFile(r.ctx())
	if err != nil {
		return err
	}

	if len(data) == 0 {
		if err := stream.Send(&remotehandsv1.WriteFileChunk{Path: path, Final: true}); err != nil {
			return err
		}
	}
	for off := 0; off < len(data); off += writeChunkSize {
		end := off + writeChunkSize
		if end > len(data) {
			end = len(data)
		}
		final := end == len(data)
		if err := stream.Send(&remotehandsv1.WriteFileChunk{Path: path, Data: data[off:end], Final: final}); err != nil {
			return err
		}
	}

	_, err = stream.CloseAndRecv()
	return err
}

// node repraesentiert eine Datei oder ein Verzeichnis unterhalb der
// Projekt-Wurzel des Knotens. path ist relativ zur Wurzel (leer = Wurzel).
type node struct {
	fs.Inode
	rfs  *remoteFS
	path string
}

var _ fs.NodeGetattrer = (*node)(nil)
var _ fs.NodeLookuper = (*node)(nil)
var _ fs.NodeOpener = (*node)(nil)
var _ fs.NodeReader = (*node)(nil)
var _ fs.NodeReaddirer = (*node)(nil)
var _ fs.NodeWriter = (*node)(nil)
var _ fs.NodeCreater = (*node)(nil)
var _ fs.NodeSetattrer = (*node)(nil)
var _ fs.NodeRenamer = (*node)(nil)
var _ fs.NodeUnlinker = (*node)(nil)
var _ fs.NodeRmdirer = (*node)(nil)
var _ fs.NodeFlusher = (*node)(nil)
var _ fs.NodeReleaser = (*node)(nil)

// fileHandle buffert den Inhalt eines offenen Handles lokal im Speicher.
// Write() aendert nur den Puffer; erst Flush/Release schickt den
// kompletten Inhalt EINMAL zum Knoten zurueck. Vorher las/schrieb jeder
// einzelne Write()-Aufruf (ein FUSE-Write pro Kernel-Chunk, typischerweise
// 128KB-1MB) die gesamte Remote-Datei neu - quadratisch langsam bei
// grossen Dateien (siehe DECISIONS.md, Fix fuer den ai-cloud-daemon-FUSE-
// Mount, Dezember 2026).
type fileHandle struct {
	node   *node
	buf    []byte
	loaded bool
	dirty  bool
}

func (fh *fileHandle) ensureLoaded() error {
	if fh.loaded {
		return nil
	}
	data, err := fh.node.rfs.readFull(fh.node.path)
	if err != nil {
		return err
	}
	fh.buf = data
	fh.loaded = true
	return nil
}

func (fh *fileHandle) flush() syscall.Errno {
	if !fh.dirty {
		return 0
	}
	if err := fh.node.rfs.writeFull(fh.node.path, fh.buf); err != nil {
		return syscall.EIO
	}
	fh.dirty = false
	return 0
}

func (n *node) childPath(name string) string {
	if n.path == "" {
		return name
	}
	return n.path + "/" + name
}

func (n *node) statToAttr(stat *remotehandsv1.StatResponse, out *fuse.Attr) {
	out.Size = uint64(stat.Size)
	if stat.IsDir {
		out.Mode = syscall.S_IFDIR | 0o755
	} else {
		out.Mode = syscall.S_IFREG | 0o644
	}
}

func (n *node) Getattr(ctx context.Context, f fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	// Ein offenes Handle mit gepuffertem Inhalt kennt die aktuelle Groesse
	// bereits (auch ungeflushte Writes) - Remote-Stat wuerde hier die alte,
	// noch nicht zurueckgeschriebene Groesse liefern.
	if fh, ok := f.(*fileHandle); ok && fh.loaded {
		out.Attr.Size = uint64(len(fh.buf))
		out.Attr.Mode = syscall.S_IFREG | 0o644
		return 0
	}

	stat, err := n.rfs.client.Stat(n.rfs.ctx(), &remotehandsv1.StatRequest{Path: n.path})
	if err != nil || !stat.Exists {
		return syscall.ENOENT
	}
	n.statToAttr(stat, &out.Attr)
	return 0
}

func (n *node) Lookup(ctx context.Context, name string, out *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	childPath := n.childPath(name)
	stat, err := n.rfs.client.Stat(n.rfs.ctx(), &remotehandsv1.StatRequest{Path: childPath})
	if err != nil || !stat.Exists {
		return nil, syscall.ENOENT
	}

	child := &node{rfs: n.rfs, path: childPath}
	n.statToAttr(stat, &out.Attr)

	mode := uint32(syscall.S_IFREG)
	if stat.IsDir {
		mode = syscall.S_IFDIR
	}
	return n.NewInode(ctx, child, fs.StableAttr{Mode: mode}), 0
}

func (n *node) Readdir(ctx context.Context) (fs.DirStream, syscall.Errno) {
	list, err := n.rfs.client.ListDir(n.rfs.ctx(), &remotehandsv1.ListDirRequest{Path: n.path})
	if err != nil {
		return nil, syscall.EIO
	}

	entries := make([]fuse.DirEntry, 0, len(list.Entries))
	for _, e := range list.Entries {
		mode := uint32(syscall.S_IFREG)
		if e.IsDir {
			mode = syscall.S_IFDIR
		}
		entries = append(entries, fuse.DirEntry{Name: e.Name, Mode: mode})
	}
	return fs.NewListDirStream(entries), 0
}

func (n *node) Open(ctx context.Context, flags uint32) (fs.FileHandle, uint32, syscall.Errno) {
	return &fileHandle{node: n}, 0, 0
}

func (n *node) Read(ctx context.Context, f fs.FileHandle, dest []byte, off int64) (fuse.ReadResult, syscall.Errno) {
	var data []byte
	if fh, ok := f.(*fileHandle); ok {
		if err := fh.ensureLoaded(); err != nil {
			return nil, syscall.EIO
		}
		data = fh.buf
	} else {
		var err error
		data, err = n.rfs.readFull(n.path)
		if err != nil {
			return nil, syscall.EIO
		}
	}

	if off >= int64(len(data)) {
		return fuse.ReadResultData(nil), 0
	}
	end := off + int64(len(dest))
	if end > int64(len(data)) {
		end = int64(len(data))
	}
	return fuse.ReadResultData(data[off:end]), 0
}

// Write schreibt nur in den Puffer des offenen Handles - der Remote-
// Knoten wird erst bei Flush/Release einmal aktualisiert. Ohne Handle
// (sollte praktisch nicht vorkommen) bleibt das alte Read-Modify-Write
// pro Aufruf als Fallback.
func (n *node) Write(ctx context.Context, f fs.FileHandle, data []byte, off int64) (uint32, syscall.Errno) {
	fh, ok := f.(*fileHandle)
	if !ok {
		existing, _ := n.rfs.readFull(n.path)
		end := off + int64(len(data))
		if int64(len(existing)) < end {
			grown := make([]byte, end)
			copy(grown, existing)
			existing = grown
		}
		copy(existing[off:end], data)
		if err := n.rfs.writeFull(n.path, existing); err != nil {
			return 0, syscall.EIO
		}
		return uint32(len(data)), 0
	}

	if err := fh.ensureLoaded(); err != nil {
		return 0, syscall.EIO
	}
	end := off + int64(len(data))
	if int64(len(fh.buf)) < end {
		grown := make([]byte, end)
		copy(grown, fh.buf)
		fh.buf = grown
	}
	copy(fh.buf[off:end], data)
	fh.dirty = true
	return uint32(len(data)), 0
}

// Flush wird bei close(2) aufgerufen (ggf. mehrfach bei dup'ten FDs) -
// schreibt gepufferte Aenderungen genau einmal zurueck.
func (n *node) Flush(ctx context.Context, f fs.FileHandle) syscall.Errno {
	fh, ok := f.(*fileHandle)
	if !ok {
		return 0
	}
	return fh.flush()
}

// Release laeuft, wenn die letzte Referenz auf das Handle faellt - dient
// als Backstop, falls kein Flush kam.
func (n *node) Release(ctx context.Context, f fs.FileHandle) syscall.Errno {
	fh, ok := f.(*fileHandle)
	if !ok {
		return 0
	}
	return fh.flush()
}

// Setattr wird u.a. fuer O_TRUNC beim Oeffnen zum Ueberschreiben gebraucht -
// der Kernel kuerzt die Datei per Setattr(size=0), bevor er schreibt.
func (n *node) Setattr(ctx context.Context, f fs.FileHandle, in *fuse.SetAttrIn, out *fuse.AttrOut) syscall.Errno {
	if size, ok := in.GetSize(); ok {
		if fh, isHandle := f.(*fileHandle); isHandle {
			// Truncate auf 0 braucht den alten Inhalt nicht - kein
			// Remote-Lesen noetig, der Rest kommt sowieso per Write/Flush.
			if size == 0 {
				fh.buf = nil
				fh.loaded = true
			} else {
				if err := fh.ensureLoaded(); err != nil {
					return syscall.EIO
				}
				if int64(size) <= int64(len(fh.buf)) {
					fh.buf = fh.buf[:size]
				} else {
					grown := make([]byte, size)
					copy(grown, fh.buf)
					fh.buf = grown
				}
			}
			fh.dirty = true
			out.Attr.Size = uint64(len(fh.buf))
			out.Attr.Mode = syscall.S_IFREG | 0o644
			return 0
		}

		data, _ := n.rfs.readFull(n.path)
		if int64(size) <= int64(len(data)) {
			data = data[:size]
		} else {
			grown := make([]byte, size)
			copy(grown, data)
			data = grown
		}
		if err := n.rfs.writeFull(n.path, data); err != nil {
			return syscall.EIO
		}
	}

	stat, err := n.rfs.client.Stat(n.rfs.ctx(), &remotehandsv1.StatRequest{Path: n.path})
	if err == nil && stat.Exists {
		n.statToAttr(stat, &out.Attr)
	}
	return 0
}

// Rename wird fuer atomare Writes per Temp-Datei+Rename gebraucht, das
// gaengige Muster vieler Werkzeuge (so auch unser eigener Write-Mechanismus).
func (n *node) Rename(ctx context.Context, name string, newParent fs.InodeEmbedder, newName string, flags uint32) syscall.Errno {
	newParentNode, ok := newParent.(*node)
	if !ok {
		return syscall.EINVAL
	}

	oldPath := n.childPath(name)
	newPath := newParentNode.childPath(newName)

	if _, err := n.rfs.client.Rename(n.rfs.ctx(), &remotehandsv1.RenameRequest{OldPath: oldPath, NewPath: newPath}); err != nil {
		return syscall.EIO
	}
	return 0
}

// Unlink loescht eine Datei. Ohne diese Methode wuerde go-fuse per Default
// stillschweigend Erfolg melden, ohne etwas zu tun (reine Kernel-Illusion) -
// das waere schlimmer als ein offener Fehler.
func (n *node) Unlink(ctx context.Context, name string) syscall.Errno {
	if _, err := n.rfs.client.Remove(n.rfs.ctx(), &remotehandsv1.RemoveRequest{Path: n.childPath(name)}); err != nil {
		return syscall.EIO
	}
	return 0
}

// Rmdir loescht ein leeres Verzeichnis - gleiches Default-Problem wie bei
// Unlink, siehe dort.
func (n *node) Rmdir(ctx context.Context, name string) syscall.Errno {
	if _, err := n.rfs.client.Remove(n.rfs.ctx(), &remotehandsv1.RemoveRequest{Path: n.childPath(name)}); err != nil {
		return syscall.EIO
	}
	return 0
}

func (n *node) Create(ctx context.Context, name string, flags uint32, mode uint32, out *fuse.EntryOut) (*fs.Inode, fs.FileHandle, uint32, syscall.Errno) {
	childPath := n.childPath(name)
	if err := n.rfs.writeFull(childPath, nil); err != nil {
		return nil, nil, 0, syscall.EIO
	}

	child := &node{rfs: n.rfs, path: childPath}
	inode := n.NewInode(ctx, child, fs.StableAttr{Mode: syscall.S_IFREG})
	// Remote ist bereits bestaetigt leer (writeFull oben) - das Handle
	// kann das direkt als geladenen Stand uebernehmen, ohne erneut zu lesen.
	return inode, &fileHandle{node: child, loaded: true}, 0, 0
}
