// Package execrunner enthaelt die Kernlogik fuer Befehlsausfuehrung von
// Remote Hands. Kennt kein gRPC - reiner Go-Code. Jede Anfrage laeuft
// zuerst durch guard.ValidateExec, bevor ein Prozess gestartet wird.
package execrunner

import (
	"errors"
	"os/exec"

	"github.com/52756f/ai-cloud-daemon/internal/guard"
)

// Service fuehrt Befehle innerhalb einer festen Projekt-Wurzel aus.
type Service struct {
	root string
}

// New erstellt einen Service, der Arbeitsverzeichnisse relativ zu root
// aufloest.
func New(root string) *Service {
	return &Service{root: root}
}

// Request beschreibt eine angefragte Befehlsausfuehrung. WorkingDir ist
// relativ zur Projekt-Wurzel des Service.
type Request struct {
	WorkingDir string
	Argv       []string
	Env        map[string]string
}

// Result ist das Ergebnis einer abgeschlossenen Befehlsausfuehrung. Ein
// Nicht-Null-Exitcode ist kein Go-error - nur ein fehlgeschlagener Start
// (z.B. Guard-Verstoss, Programm nicht gefunden) ist einer.
type Result struct {
	ExitCode int
}

type writerFunc func(p []byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// Run fuehrt den Befehl aus req aus und streamt stdout/stderr ueber die
// uebergebenen Callbacks, sobald Daten anfallen.
func (s *Service) Run(req Request, onStdout, onStderr func([]byte)) (Result, error) {
	workDir, err := guard.ValidateExec(guard.ExecRequest{
		Root:       s.root,
		WorkingDir: req.WorkingDir,
		Argv:       req.Argv,
	})
	if err != nil {
		return Result{}, err
	}

	cmd := exec.Command(req.Argv[0], req.Argv[1:]...)
	cmd.Dir = workDir
	cmd.Stdout = writerFunc(func(p []byte) (int, error) {
		onStdout(p)
		return len(p), nil
	})
	cmd.Stderr = writerFunc(func(p []byte) (int, error) {
		onStderr(p)
		return len(p), nil
	})
	for k, v := range req.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}

	runErr := cmd.Run()
	if runErr == nil {
		return Result{ExitCode: 0}, nil
	}

	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		return Result{ExitCode: exitErr.ExitCode()}, nil
	}

	return Result{}, runErr
}
