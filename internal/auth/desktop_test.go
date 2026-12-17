//go:build darwin

package auth

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha1"
	"testing"
)

func TestDecryptChromiumCookie(t *testing.T) {
	password := "test-safe-storage-secret"
	key, err := pbkdf2.Key(sha1.New, password, []byte("saltysalt"), 1003, 16)
	if err != nil {
		t.Fatalf("pbkdf2: %v", err)
	}
	// Simulate Chromium DB v24+ with 32-byte domain hash prefix before xoxd- cookie.
	prefix := bytes.Repeat([]byte{0x42}, 32)
	payload := append(prefix, []byte("xoxd-abc123%2Fdef%3D")...)
	pad := aes.BlockSize - (len(payload) % aes.BlockSize)
	payload = append(payload, bytes.Repeat([]byte{byte(pad)}, pad)...)

	block, _ := aes.NewCipher(key)
	ct := make([]byte, len(payload))
	cipher.NewCBCEncrypter(block, []byte("                ")).CryptBlocks(ct, payload)
	enc := append([]byte("v10"), ct...)

	got, err := decryptChromiumCookie(enc, password)
	if err != nil {
		t.Fatalf("decryptChromiumCookie: %v", err)
	}
	if got != "xoxd-abc123/def=" {
		t.Fatalf("got %q, want xoxd-abc123/def=", got)
	}
}
