package iam

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Password length limits, in characters. App users follow the API contract;
// console accounts, which reach a whole tenant, need more.
const (
	MinUserPassword    = 8
	MaxUserPassword    = 64
	MinConsolePassword = 10
	MaxConsolePassword = 128
)

// The parameters of argon2id for new hashes. They are stored in each hash, so
// they can be raised without invalidating existing passwords.
const (
	argonMemory  = 19 * 1024 // KiB
	argonTime    = 2
	argonThreads = 1
	argonKeyLen  = 32
	argonSaltLen = 16
)

// CheckPassword applies a length policy to a new password.
func CheckPassword(field, password string, minimum, maximum int) error {
	switch n := utf8.RuneCountInString(password); {
	case n == 0:
		return &Invalid{field, Required}
	case n < minimum:
		return &Invalid{field, TooShort}
	case n > maximum:
		return &Invalid{field, TooLong}
	}
	return nil
}

// hashPassword returns a hash in the PHC string format:
// $argon2id$v=19$m=19456,t=2,p=1$salt$key
func hashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("iam: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	b64 := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads, b64(salt), b64(key)), nil
}

var errBadHash = errors.New("iam: unreadable password hash")

// verifyPassword reports whether password is the one hashed, using the
// parameters stored in the hash.
func verifyPassword(hash, password string) (bool, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errBadHash
	}
	var version int
	var memory, passes uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errBadHash
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &passes, &threads); err != nil || passes == 0 || threads == 0 || memory > 1<<20 {
		return false, errBadHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, errBadHash
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) < 16 {
		return false, errBadHash
	}
	got := argon2.IDKey([]byte(password), salt, passes, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// hash and verify are the two functions above under the concurrency limit.
func (s *Service) hash(ctx context.Context, password string) (string, error) {
	if err := s.acquire(ctx); err != nil {
		return "", err
	}
	defer func() { <-s.hashing }()
	return hashPassword(password)
}

// verify checks password against hash. An empty hash, meaning there is no such
// account or it has no password, takes as long and is never a match.
func (s *Service) verify(ctx context.Context, hash, password string) (bool, error) {
	if err := s.acquire(ctx); err != nil {
		return false, err
	}
	defer func() { <-s.hashing }()
	known := hash != ""
	if !known {
		hash = s.dummy
	}
	// A longer password cannot have been accepted; do not spend memory on it.
	if len(password) > 4*MaxConsolePassword {
		password = password[:4*MaxConsolePassword]
		known = false
	}
	ok, err := verifyPassword(hash, password)
	return ok && known, err
}

func (s *Service) acquire(ctx context.Context) error {
	select {
	case s.hashing <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
