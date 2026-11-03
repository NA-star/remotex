package auth

import "testing"

func TestHashAndVerify(t *testing.T) {
	const pw = "CorrectHorseBatteryStaple9!"
	h, err := HashPassword(pw)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if len(h) < 60 {
		t.Fatalf("hash too short: %q", h)
	}
	ok, err := VerifyPassword(h, pw)
	if err != nil || !ok {
		t.Fatalf("verify correct password failed: ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword(h, "wrong-password")
	if err != nil {
		t.Fatalf("verify wrong returned err: %v", err)
	}
	if ok {
		t.Fatal("wrong password verified")
	}
}

func TestVerifyRejectsMalformed(t *testing.T) {
	if _, err := VerifyPassword("not-a-hash", "x"); err == nil {
		t.Fatal("expected error for malformed hash")
	}
}
