package crypto

import (
	"crypto/aes"
	"testing"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	var key [32]byte
	var iv [aes.BlockSize]byte
	for i := range key {
		key[i] = byte(i)
	}
	for i := range iv {
		iv[i] = byte(i + 32)
	}
	s, err := New(key, iv)
	if err != nil {
		t.Fatal(err)
	}

	original := []byte("Hello, CatseMeow!  test padding!") // 32 bytes
	buf := make([]byte, len(original))
	copy(buf, original)

	if err := s.Encrypt(buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) == string(original) {
		t.Fatal("encrypt did not change data")
	}
	if err := s.Decrypt(buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != string(original) {
		t.Fatalf("round-trip failed: got %q", buf)
	}
}

func TestCeil16(t *testing.T) {
	cases := [][2]int{{0, 16}, {1, 16}, {16, 16}, {17, 32}, {32, 32}, {33, 48}}
	for _, c := range cases {
		if got := Ceil16(c[0]); got != c[1] {
			t.Errorf("Ceil16(%d) = %d, want %d", c[0], got, c[1])
		}
	}
}
