package crypto

import (
	"testing"
)

func TestPasswordHash(t *testing.T) {
	h, err := HashPassword("correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, "correct-horse-battery") {
		t.Fatal("should match")
	}
	if CheckPassword(h, "wrong") {
		t.Fatal("should not match")
	}
}

func TestEncryptRoundTrip(t *testing.T) {
	key, err := ParseMasterKey("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	ct, err := Encrypt(key, []byte(`{"bot_token":"secret"}`))
	if err != nil {
		t.Fatal(err)
	}
	pt, err := Decrypt(key, ct)
	if err != nil {
		t.Fatal(err)
	}
	if string(pt) != `{"bot_token":"secret"}` {
		t.Fatalf("got %s", pt)
	}
}

func TestTokenHash(t *testing.T) {
	a := SHA256Hex("abc")
	b := SHA256Hex("abc")
	c := SHA256Hex("abd")
	if a != b || a == c {
		t.Fatal("hash invariant")
	}
}
