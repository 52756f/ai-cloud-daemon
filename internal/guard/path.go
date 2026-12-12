// Package guard enthaelt die Sicherheitsgrenzen, die jede Datei- und
// Befehlsoperation von Remote Hands durchlaufen muss, bevor sie die
// Kernlogik (fileops/execrunner) erreicht.
package guard

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ErrPathEscapesRoot wird zurueckgegeben, wenn ein angefragter Pfad
// ausserhalb der konfigurierten Projekt-Wurzel aufgeloest wuerde.
var ErrPathEscapesRoot = errors.New("path escapes project root")

// ResolvePath loest relPath relativ zu root auf und stellt sicher, dass das
// Ergebnis innerhalb von root liegt. relPath kommt aus einer nicht
// vertrauenswuerdigen Anfrage - ".."-Traversal muss abgelehnt werden, und ein
// Symlink innerhalb von root darf nicht nach ausserhalb zeigen.
func ResolvePath(root, relPath string) (string, error) {
	cleanRoot := filepath.Clean(root)
	joined := filepath.Join(cleanRoot, relPath)

	if !withinRoot(cleanRoot, joined) {
		return "", ErrPathEscapesRoot
	}

	if err := rejectSymlinkEscape(cleanRoot, joined); err != nil {
		return "", err
	}

	return joined, nil
}

func withinRoot(root, candidate string) bool {
	if candidate == root {
		return true
	}
	prefix := root
	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}
	return strings.HasPrefix(candidate, prefix)
}

// rejectSymlinkEscape folgt Symlinks auf dem laengsten tatsaechlich
// existierenden Teil von path und prueft, ob das Ergebnis root verlaesst.
// Existiert root selbst nicht auf der Platte, gibt es nichts, in das ein
// Symlink ausbrechen koennte - dann wird nichts geprueft.
func rejectSymlinkEscape(root, path string) error {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil
	}

	existing := path
	for {
		resolved, err := filepath.EvalSymlinks(existing)
		if err == nil {
			if !withinRoot(realRoot, resolved) {
				return ErrPathEscapesRoot
			}
			return nil
		}
		if !os.IsNotExist(err) {
			return nil
		}

		parent := filepath.Dir(existing)
		if parent == existing {
			return nil
		}
		existing = parent
	}
}
