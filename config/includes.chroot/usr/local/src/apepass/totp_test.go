package main

import (
	"testing"
	"time"
)

func TestTOTPAndPasswordGen(t *testing.T) {
	// RFC 6238 test vector (SHA-1, "12345678901234567890" in base32 = GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ)
	code, rem, err := generateTOTP("GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", time.Unix(59, 0))
	if err != nil || code != "287082" || rem != 1 {
		t.Fatalf("unexpected TOTP: code=%q rem=%d err=%v", code, rem, err)
	}
	if sec := extractOTPSecret("pass\notpauth://totp/GitHub:user?secret=JBSWY3DPEHPK3PXP&issuer=GitHub\n"); sec != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("failed to extract OTP secret: %q", sec)
	}
	if pwd := generatePassword(24); len(pwd) != 24 {
		t.Fatalf("expected 24-char password, got %d", len(pwd))
	}
}
