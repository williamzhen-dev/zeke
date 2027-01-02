package auth

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // Have I Been Pwned is indexed by SHA-1; not used for storage
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"zeke/backend/internal/httpx"
)

const (
	// Keep the limits in step with web/app/schemas/auth.ts.
	minPasswordRunes = 15
	maxPasswordRunes = 128
	maxPasswordBytes = maxPasswordRunes * utf8.UTFMax

	// OWASP's minimum for Argon2id. Raising these keeps old hashes verifiable
	// because each one records its own settings.
	argonMemoryKiB = 19 * 1024
	argonTime      = 2
	argonThreads   = 1
	argonKeyLen    = 32
	argonSaltLen   = 16
	// maxConcurrentHashes bounds the memory a burst of logins can claim.
	maxConcurrentHashes = 4

	breachTimeout = 3 * time.Second
)

// hasher hashes passwords, a few at a time.
type hasher struct {
	slots chan struct{}
	// dummy is verified against when there is no real hash, so that unknown
	// accounts take as long to reject as wrong passwords.
	dummy string
}

func newHasher() *hasher {
	return &hasher{slots: make(chan struct{}, maxConcurrentHashes), dummy: encodeHash(rand.Text())}
}

func (h *hasher) acquire(ctx context.Context) error {
	select {
	case h.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *hasher) hash(ctx context.Context, password string) (string, error) {
	if err := h.acquire(ctx); err != nil {
		return "", err
	}
	defer func() { <-h.slots }()
	return encodeHash(password), nil
}

func (h *hasher) verify(ctx context.Context, encoded, password string) (bool, error) {
	if err := h.acquire(ctx); err != nil {
		return false, err
	}
	defer func() { <-h.slots }()
	return verifyHash(encoded, password)
}

func encodeHash(password string) string {
	salt := make([]byte, argonSaltLen)
	_, _ = rand.Read(salt) // never fails
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemoryKiB, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

func verifyHash(encoded, password string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("unrecognised password hash")
	}
	var memory, iterations uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &threads); err != nil {
		return false, fmt.Errorf("password hash settings: %w", err)
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("password hash salt: %w", err)
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, fmt.Errorf("password hash key: %w", err)
	}
	got := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(want))) //nolint:gosec // key length is 32
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// checkNewPassword applies the password rule. There are deliberately no
// composition requirements.
func (s *Service) checkNewPassword(ctx context.Context, password string) error {
	switch n := utf8.RuneCountInString(password); {
	case n < minPasswordRunes:
		return httpx.NewError(http.StatusUnprocessableEntity,
			fmt.Sprintf("password must be at least %d characters", minPasswordRunes))
	case n > maxPasswordRunes:
		return httpx.NewError(http.StatusUnprocessableEntity,
			fmt.Sprintf("password must be at most %d characters", maxPasswordRunes))
	}
	breached, err := s.breaches.contains(ctx, password)
	if err != nil {
		// An outage elsewhere must not stop artists setting a password.
		s.logger.WarnContext(ctx, "password leak check skipped", "error", err)
		return nil
	}
	if breached {
		return httpx.NewError(http.StatusUnprocessableEntity,
			"this password has appeared in a data breach; choose another")
	}
	return nil
}

// breachChecker asks Have I Been Pwned whether a password has leaked, sending
// only the first five characters of its hash.
type breachChecker struct {
	url    string
	client *http.Client
}

func (b breachChecker) contains(ctx context.Context, password string) (bool, error) {
	sum := sha1.Sum([]byte(password)) //nolint:gosec // see import
	digest := strings.ToUpper(hex.EncodeToString(sum[:]))
	prefix, suffix := digest[:5], digest[5:]

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.url+prefix, nil)
	if err != nil {
		return false, fmt.Errorf("build leak check request: %w", err)
	}
	// Padding hides the real response size from anyone watching the network.
	req.Header.Set("Add-Padding", "true")
	res, err := b.client.Do(req)
	if err != nil {
		return false, fmt.Errorf("leak check: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return false, fmt.Errorf("leak check: status %d", res.StatusCode)
	}

	lines := bufio.NewScanner(res.Body)
	for lines.Scan() {
		if found, count, _ := strings.Cut(strings.TrimSpace(lines.Text()), ":"); found == suffix {
			// Padding entries have a count of zero.
			return count != "0", nil
		}
	}
	return false, lines.Err()
}
