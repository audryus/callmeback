package callmeback

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// GenerateToken creates a random session token and its SHA-256 hash. The
// token goes to the browser once; only the hash goes to the database, so a
// leaked database can't be used to act as anyone.
//
// 256 random bits make guessing impossible, which is why the hash needs no
// salt and can be looked up directly.
func GenerateToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token), nil
}

// HashToken returns the SHA-256 hash of token, as stored in the database.
func HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
