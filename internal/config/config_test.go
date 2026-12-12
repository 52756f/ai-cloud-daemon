package config

import "testing"

func lookup(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoad_RejectsMissingRoot(t *testing.T) {
	_, err := Load(lookup(map[string]string{
		"REMOTE_HANDS_TOKEN":     "secret",
		"REMOTE_HANDS_CERT_FILE": "cert.pem",
		"REMOTE_HANDS_KEY_FILE":  "key.pem",
	}))
	if err == nil {
		t.Fatal("expected error for missing REMOTE_HANDS_ROOT, got nil")
	}
}

func TestLoad_RejectsMissingToken(t *testing.T) {
	_, err := Load(lookup(map[string]string{
		"REMOTE_HANDS_ROOT":      "/data/project",
		"REMOTE_HANDS_CERT_FILE": "cert.pem",
		"REMOTE_HANDS_KEY_FILE":  "key.pem",
	}))
	if err == nil {
		t.Fatal("expected error for missing REMOTE_HANDS_TOKEN, got nil")
	}
}

func TestLoad_RejectsMissingTLSCertOrKey(t *testing.T) {
	_, err := Load(lookup(map[string]string{
		"REMOTE_HANDS_ROOT":  "/data/project",
		"REMOTE_HANDS_TOKEN": "secret",
	}))
	if err == nil {
		t.Fatal("expected error for missing TLS cert/key, got nil")
	}
}

func TestLoad_ReturnsConfigWithDefaultAddr(t *testing.T) {
	cfg, err := Load(lookup(map[string]string{
		"REMOTE_HANDS_ROOT":      "/data/project",
		"REMOTE_HANDS_TOKEN":     "secret",
		"REMOTE_HANDS_CERT_FILE": "cert.pem",
		"REMOTE_HANDS_KEY_FILE":  "key.pem",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Addr != ":8443" {
		t.Fatalf("got Addr %q, want default %q", cfg.Addr, ":8443")
	}
	if cfg.Root != "/data/project" || cfg.Token != "secret" {
		t.Fatalf("got %+v, root/token not wired through", cfg)
	}
}
