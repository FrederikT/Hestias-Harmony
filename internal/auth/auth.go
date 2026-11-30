package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"
)

const (
	RoleAdmin Role = "admin"
	RoleUser  Role = "user"
	RoleKiosk Role = "kiosk"
)

type Role string

type User struct {
	ID           uuid.UUID `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	Role         Role      `json:"role"`
	CreatedAtUTC time.Time `json:"createdAtUtc"`
}

type Session struct {
	TokenHash    string
	UserID       uuid.UUID
	ExpiresAtUTC time.Time
	CreatedAtUTC time.Time
}

type CollectorToken struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	TokenPrefix  string     `json:"tokenPrefix"`
	TokenHash    string     `json:"-"`
	RevokedAtUTC *time.Time `json:"revokedAtUtc,omitempty"`
	LastUsedAt   *time.Time `json:"lastUsedAtUtc,omitempty"`
	CreatedAtUTC time.Time  `json:"createdAtUtc"`
}

type KioskToken struct {
	ID                 uuid.UUID  `json:"id"`
	Name               string     `json:"name"`
	TokenPrefix        string     `json:"tokenPrefix"`
	TokenHash          string     `json:"-"`
	DefaultDashboardID *string    `json:"defaultDashboardId,omitempty"`
	RevokedAtUTC       *time.Time `json:"revokedAtUtc,omitempty"`
	LastUsedAt         *time.Time `json:"lastUsedAtUtc,omitempty"`
	CreatedAtUTC       time.Time  `json:"createdAtUtc"`
}

// Principal represents the authenticated caller attached to a request context.
type Principal struct {
	Type               string    `json:"type"` // "user" or "kiosk"
	ID                 uuid.UUID `json:"id"`
	Username           string    `json:"username"`
	Role               Role      `json:"role"`
	DefaultDashboardID *string   `json:"defaultDashboardId,omitempty"`
}

type contextKey string

const principalKey contextKey = "hestia_principal"

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey).(Principal)
	return p, ok
}

// Argon2id parameters aligned with OWASP recommendations.
const (
	argonMemory  = 64 * 1024
	argonTime    = 3
	argonThreads = 2
	argonKeyLen  = 32
	saltLen      = 16
)

// HashPassword hashes a plaintext password using Argon2id with a random salt.
func HashPassword(password string) (string, error) {
	if len(password) < 8 {
		return "", errors.New("password must be at least 8 characters")
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemory,
		argonTime,
		argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

// VerifyPassword compares a plaintext password against a stored Argon2id hash in constant time.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var mem uint32
	var iter uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &iter, &threads); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	computed := argon2.IDKey([]byte(password), salt, iter, mem, threads, uint32(len(expectedHash)))
	return subtle.ConstantTimeCompare(computed, expectedHash) == 1
}

// GenerateOpaqueToken generates a cryptographically random bearer/session token
// and returns (plaintext, prefix, sha256HexHash).
func GenerateOpaqueToken(prefixTag string) (string, string, string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", "", fmt.Errorf("generate random token: %w", err)
	}
	raw := prefixTag + "_" + base64.RawURLEncoding.EncodeToString(buf)
	prefix := raw
	if len(prefix) > 12 {
		prefix = prefix[:12]
	}
	return raw, prefix, HashToken(raw), nil
}

// HashToken returns the hex-encoded SHA-256 hash of a bearer/session token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
