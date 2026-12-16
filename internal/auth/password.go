package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/pbkdf2"
)

const defaultIterations = 1_000_000
const saltAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// VerifyPassword checks a Django-format pbkdf2_sha256 hash.
func VerifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2_sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter <= 0 {
		return false
	}
	salt := parts[2]
	want := parts[3]
	got := pbkdf2.Key([]byte(password), []byte(salt), iter, sha256.Size, sha256.New)
	encodedGot := base64.StdEncoding.EncodeToString(got)
	return subtle.ConstantTimeCompare([]byte(encodedGot), []byte(want)) == 1
}

// HashPassword creates a Django-compatible pbkdf2_sha256 hash.
func HashPassword(password string) (string, error) {
	salt, err := randomString(22, saltAlphabet)
	if err != nil {
		return "", err
	}
	key := pbkdf2.Key([]byte(password), []byte(salt), defaultIterations, sha256.Size, sha256.New)
	return fmt.Sprintf("pbkdf2_sha256$%d$%s$%s", defaultIterations, salt, base64.StdEncoding.EncodeToString(key)), nil
}

func randomString(n int, alphabet string) (string, error) {
	out := make([]byte, n)
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	for i := range out {
		out[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return string(out), nil
}
