package auth

import (
	"strings"
	"testing"
)

// Generated with Python hashlib.pbkdf2_hmac('sha256', b'testpassword', b'testsalt', 260000)
const djangoVector = "pbkdf2_sha256$260000$testsalt$z/3roiouV4LD9aUDnYdzzbnjolIcHU1Bwna/8nmHu6Q="

func TestVerifyPassword(t *testing.T) {
	if !VerifyPassword(djangoVector, "testpassword") {
		t.Fatal("valid password rejected")
	}
	if VerifyPassword(djangoVector, "wrong") {
		t.Fatal("wrong password accepted")
	}
	if VerifyPassword("bogus", "testpassword") {
		t.Fatal("bogus hash accepted")
	}
}

func TestHashPasswordRoundtrip(t *testing.T) {
	h, err := HashPassword("s3cret")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "pbkdf2_sha256$1000000$") {
		t.Fatalf("unexpected format: %s", h)
	}
	if !VerifyPassword(h, "s3cret") {
		t.Fatal("hash did not verify")
	}
	if VerifyPassword(h, "other") {
		t.Fatal("wrong password verified")
	}
}
