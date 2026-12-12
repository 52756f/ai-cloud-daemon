// Package logging stellt strukturiertes Logging fuer Remote Hands bereit.
// Rotation ist Deployment-Sache (systemd/journald oder logrotate), nicht
// Teil dieses Pakets.
package logging

import (
	"crypto/sha256"
	"encoding/hex"
)

// TokenID liefert einen kurzen, nicht umkehrbaren Fingerabdruck eines
// Tokens - fuers Logging, ohne das Token selbst preiszugeben (siehe
// ARCHITECTURE.md: "Token-ID, nicht der Token selbst").
func TokenID(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:8])
}
