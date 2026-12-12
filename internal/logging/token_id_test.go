package logging

import (
	"strings"
	"testing"
)

func TestTokenID_DoesNotRevealToken(t *testing.T) {
	id := TokenID("super-secret-token")
	if strings.Contains(id, "super-secret-token") {
		t.Fatal("token ID must not contain the raw token")
	}
}

func TestTokenID_IsStableForSameToken(t *testing.T) {
	first := TokenID("abc")
	second := TokenID("abc")
	if first != second {
		t.Fatalf("token ID must be deterministic for the same token: got %q and %q", first, second)
	}
}

func TestTokenID_DiffersForDifferentTokens(t *testing.T) {
	if TokenID("abc") == TokenID("xyz") {
		t.Fatal("token ID should differ for different tokens")
	}
}
