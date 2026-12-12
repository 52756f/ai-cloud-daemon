// Package config laedt die Konfiguration von Remote Hands aus
// Umgebungsvariablen - Token, Zertifikatspfade, Projekt-Wurzelverzeichnis.
package config

import "fmt"

// Config beschreibt alles, was ein Remote-Hands-Prozess zum Start braucht.
type Config struct {
	Root     string
	Token    string
	Addr     string
	CertFile string
	KeyFile  string
}

// defaultAddr wird verwendet, wenn REMOTE_HANDS_ADDR nicht gesetzt ist.
const defaultAddr = ":8443"

// Load liest die Konfiguration ueber getenv (z.B. os.Getenv). Root, Token,
// CertFile und KeyFile sind sicherheitskritisch und daher Pflicht.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Root:     getenv("REMOTE_HANDS_ROOT"),
		Token:    getenv("REMOTE_HANDS_TOKEN"),
		Addr:     getenv("REMOTE_HANDS_ADDR"),
		CertFile: getenv("REMOTE_HANDS_CERT_FILE"),
		KeyFile:  getenv("REMOTE_HANDS_KEY_FILE"),
	}

	if cfg.Root == "" {
		return Config{}, fmt.Errorf("REMOTE_HANDS_ROOT is required")
	}
	if cfg.Token == "" {
		return Config{}, fmt.Errorf("REMOTE_HANDS_TOKEN is required")
	}
	if cfg.CertFile == "" || cfg.KeyFile == "" {
		return Config{}, fmt.Errorf("REMOTE_HANDS_CERT_FILE and REMOTE_HANDS_KEY_FILE are required")
	}

	if cfg.Addr == "" {
		cfg.Addr = defaultAddr
	}

	return cfg, nil
}
