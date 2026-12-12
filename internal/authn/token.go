// Package authn prueft das Token, das jede Anfrage an Remote Hands
// authentifiziert. Wird spaeter als gRPC-Interceptor eingehaengt.
package authn

import "crypto/subtle"

// VerifyToken vergleicht expected und presented zeitkonstant, um
// Timing-Seitenkanaele beim Token-Vergleich zu vermeiden.
func VerifyToken(expected, presented string) bool {
	return subtle.ConstantTimeCompare([]byte(expected), []byte(presented)) == 1
}
