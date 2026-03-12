package encrypt_test

import (
	"encoding/hex"
	"testing"

	encrypt "telegram-bot/crypto"
)

func validKey() string {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i)
	}
	return hex.EncodeToString(key)
}

func newTestEncryptor(t *testing.T) *encrypt.Encryptor {
	t.Helper()

	enc, err := encrypt.NewEncryptor(validKey())
	if err != nil {
		t.Fatalf("NewEncryptor() error = %v", err)
	}
	return enc
}

func mustEncrypt(t *testing.T, enc *encrypt.Encryptor, plaintext string) string {
	t.Helper()

	ciphertext, err := enc.Encrypt(plaintext)
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}
	return ciphertext
}

func TestNewEncryptor_Valid(t *testing.T) {
	t.Parallel()

	enc, err := encrypt.NewEncryptor(validKey())
	if err != nil {
		t.Fatalf("NewEncryptor() error = %v", err)
	}
	if enc == nil {
		t.Fatal("NewEncryptor() returned nil")
	}
}

func TestNewEncryptor_Empty(t *testing.T) {
	t.Parallel()

	if _, err := encrypt.NewEncryptor(""); err == nil {
		t.Fatal("NewEncryptor(\"\") expected error")
	}
}

func TestNewEncryptor_InvalidHex(t *testing.T) {
	t.Parallel()

	if _, err := encrypt.NewEncryptor("not-hex"); err == nil {
		t.Fatal("NewEncryptor(invalid hex) expected error")
	}
}

func TestNewEncryptor_WrongLength(t *testing.T) {
	t.Parallel()

	if _, err := encrypt.NewEncryptor("aabbccdd"); err == nil {
		t.Fatal("NewEncryptor(short key) expected error")
	}
}

func TestEncryptDecrypt(t *testing.T) {
	t.Parallel()

	enc := newTestEncryptor(t)
	const original = "nexos-abc123def456"

	ciphertext := mustEncrypt(t, enc, original)
	if ciphertext == original {
		t.Error("Encrypt() returned plaintext")
	}

	decrypted, err := enc.Decrypt(ciphertext)
	if err != nil {
		t.Fatalf("Decrypt() error = %v", err)
	}
	if decrypted != original {
		t.Errorf("Decrypt() = %q, want %q", decrypted, original)
	}
}

func TestEncrypt_DifferentCiphertexts(t *testing.T) {
	t.Parallel()

	enc := newTestEncryptor(t)

	c1 := mustEncrypt(t, enc, "same-text")
	c2 := mustEncrypt(t, enc, "same-text")
	if c1 == c2 {
		t.Error("Encrypt() produced identical ciphertexts for same plaintext (nonce should differ)")
	}
}

func TestDecrypt_InvalidHex(t *testing.T) {
	t.Parallel()

	enc := newTestEncryptor(t)
	if _, err := enc.Decrypt("not-valid-hex!"); err == nil {
		t.Error("Decrypt(invalid hex) expected error")
	}
}

func TestDecrypt_TooShort(t *testing.T) {
	t.Parallel()

	enc := newTestEncryptor(t)
	if _, err := enc.Decrypt("aabb"); err == nil {
		t.Error("Decrypt(too short) expected error")
	}
}

func TestDecrypt_Tampered(t *testing.T) {
	t.Parallel()

	enc := newTestEncryptor(t)
	ciphertext := mustEncrypt(t, enc, "secret")
	tampered := ciphertext[:len(ciphertext)-2] + "ff"

	if _, err := enc.Decrypt(tampered); err == nil {
		t.Error("Decrypt(tampered) expected error")
	}
}
