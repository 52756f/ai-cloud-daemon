// Package guard enthaelt die Sicherheitsgrenzen, die jede Datei- und
// Befehlsoperation von Remote Hands durchlaufen muss, bevor sie die
// Kernlogik (fileops/execrunner) erreicht.
package guard

import (
	"errors"
	"path/filepath"
	"strings"
)

// ErrPathEscapesRoot wird zurueckgegeben, wenn ein angefragter Pfad
// ausserhalb der konfigurierten Projekt-Wurzel aufgeloest wuerde.
var ErrPathEscapesRoot = errors.New("path escapes project root")

// ResolvePath loest relPath relativ zu root auf und stellt sicher, dass das
// Ergebnis innerhalb von root liegt. relPath kommt aus einer nicht
// vertrauenswuerdigen Anfrage - ".."-Traversal muss abgelehnt werden.
func ResolvePath(root, relPath string) (string, error) {
	cleanRoot := filepath.Clean(root)
	joined := filepath.Join(cleanRoot, relPath)

	if joined != cleanRoot && !strings.HasPrefix(joined, cleanRoot+string(filepath.Separator)) {
		return "", ErrPathEscapesRoot
	}

	return joined, nil
}
