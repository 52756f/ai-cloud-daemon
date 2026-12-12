package authn

import "testing"

func TestVerifyToken_AcceptsMatchingToken(t *testing.T) {
	if !VerifyToken("secret-123", "secret-123") {
		t.Fatal("expected matching tokens to be accepted")
	}
}

func TestVerifyToken_RejectsMismatchedToken(t *testing.T) {
	if VerifyToken("secret-123", "wrong-token") {
		t.Fatal("expected mismatched tokens to be rejected")
	}
}

func TestVerifyToken_RejectsEmptyPresentedToken(t *testing.T) {
	if VerifyToken("secret-123", "") {
		t.Fatal("expected empty presented token to be rejected")
	}
}
