// Package fileops enthaelt die Kernlogik fuer Datei-I/O von Remote Hands.
// Kennt kein gRPC - reiner Go-Code, der ueber einen root-beschraenkten
// Pfad arbeitet. Jede Operation laeuft zuerst durch guard.ResolvePath.
package fileops

import (
	"os"
	"path/filepath"

	"github.com/52756f/ai-cloud-daemon/internal/guard"
)

// Service kapselt Datei-Operationen innerhalb einer festen Projekt-Wurzel.
type Service struct {
	root string
}

// DirEntry beschreibt einen Eintrag innerhalb eines aufgelisteten
// Verzeichnisses. Entkoppelt von gRPC/Protobuf - rpcserver uebersetzt dies
// bei Bedarf in die generierten Nachrichtentypen.
type DirEntry struct {
	Name        string
	IsDir       bool
	Size        int64
	Mode        uint32
	ModTimeUnix int64
}

// StatInfo beschreibt Metadaten zu einem Pfad. Exists=false statt eines
// Fehlers fuer einen fehlenden Pfad - passend zum Proto-Vertrag, der das
// als normalen Antwortfall statt als Fehler modelliert (fuer FUSE getattr).
type StatInfo struct {
	Exists      bool
	IsDir       bool
	Size        int64
	Mode        uint32
	ModTimeUnix int64
}

// New erstellt einen Service, der alle Pfade relativ zu root aufloest.
func New(root string) *Service {
	return &Service{root: root}
}

// ReadFile liest eine Datei relativ zur Projekt-Wurzel.
func (s *Service) ReadFile(relPath string) ([]byte, error) {
	resolved, err := guard.ResolvePath(s.root, relPath)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(resolved)
}

// WriteFile schreibt eine Datei relativ zur Projekt-Wurzel. Fehlende
// Elternverzeichnisse werden innerhalb der Wurzel angelegt.
func (s *Service) WriteFile(relPath string, data []byte) error {
	resolved, err := guard.ResolvePath(s.root, relPath)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
		return err
	}

	return os.WriteFile(resolved, data, 0o644)
}

// ListDir listet den Inhalt eines Verzeichnisses relativ zur Projekt-Wurzel.
func (s *Service) ListDir(relPath string) ([]DirEntry, error) {
	resolved, err := guard.ResolvePath(s.root, relPath)
	if err != nil {
		return nil, err
	}

	dirEntries, err := os.ReadDir(resolved)
	if err != nil {
		return nil, err
	}

	entries := make([]DirEntry, 0, len(dirEntries))
	for _, de := range dirEntries {
		info, err := de.Info()
		if err != nil {
			return nil, err
		}
		entries = append(entries, DirEntry{
			Name:        de.Name(),
			IsDir:       de.IsDir(),
			Size:        info.Size(),
			Mode:        uint32(info.Mode()),
			ModTimeUnix: info.ModTime().Unix(),
		})
	}

	return entries, nil
}

// Rename benennt eine Datei innerhalb der Projekt-Wurzel um bzw. verschiebt
// sie - noetig fuer atomare Writes per Temp-Datei+Rename.
func (s *Service) Rename(oldRelPath, newRelPath string) error {
	oldResolved, err := guard.ResolvePath(s.root, oldRelPath)
	if err != nil {
		return err
	}
	newResolved, err := guard.ResolvePath(s.root, newRelPath)
	if err != nil {
		return err
	}

	return os.Rename(oldResolved, newResolved)
}

// Remove loescht eine Datei oder ein leeres Verzeichnis relativ zur
// Projekt-Wurzel (wie os.Remove).
func (s *Service) Remove(relPath string) error {
	resolved, err := guard.ResolvePath(s.root, relPath)
	if err != nil {
		return err
	}
	return os.Remove(resolved)
}

// Stat liefert Metadaten zu einem Pfad relativ zur Projekt-Wurzel. Ein
// fehlender Pfad ist kein Fehler - StatInfo.Exists wird false.
func (s *Service) Stat(relPath string) (StatInfo, error) {
	resolved, err := guard.ResolvePath(s.root, relPath)
	if err != nil {
		return StatInfo{}, err
	}

	info, err := os.Stat(resolved)
	if os.IsNotExist(err) {
		return StatInfo{Exists: false}, nil
	}
	if err != nil {
		return StatInfo{}, err
	}

	return StatInfo{
		Exists:      true,
		IsDir:       info.IsDir(),
		Size:        info.Size(),
		Mode:        uint32(info.Mode()),
		ModTimeUnix: info.ModTime().Unix(),
	}, nil
}
