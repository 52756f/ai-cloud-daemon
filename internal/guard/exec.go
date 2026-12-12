package guard

import "errors"

// ErrEmptyCommand wird zurueckgegeben, wenn eine Exec-Anfrage kein Programm
// enthaelt.
var ErrEmptyCommand = errors.New("command argv must not be empty")

// ExecRequest beschreibt eine angefragte Befehlsausfuehrung, bevor sie die
// Kernlogik (execrunner) erreicht.
type ExecRequest struct {
	Root       string
	WorkingDir string
	Argv       []string
}

// ValidateExec prueft eine Exec-Anfrage und liefert das aufgeloeste,
// root-beschraenkte Arbeitsverzeichnis zurueck.
func ValidateExec(req ExecRequest) (string, error) {
	if len(req.Argv) == 0 {
		return "", ErrEmptyCommand
	}

	return ResolvePath(req.Root, req.WorkingDir)
}
