package sanctum

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"go.laravel.com/auth"
	"hash/crc32"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// NewAccessToken is a token that was just issued. PlainTextToken is the only
// copy of the token's secret: show it to the user once, because the database
// keeps only its hash.
type NewAccessToken struct {
	AccessToken    PersonalAccessToken
	PlainTextToken string
}

// TokenOption changes a token that [CreateToken] issues.
type TokenOption func(t *PersonalAccessToken)

// WithAbilities limits the token to abilities. Without it, a token grants
// every ability, as in Laravel Sanctum.
func WithAbilities(abilities ...string) TokenOption {
	return func(t *PersonalAccessToken) {
		list := db.NewJSON(append([]string{}, abilities...))
		t.Abilities = &list
	}
}

// ExpiresAt makes the token stop working at expiresAt.
func ExpiresAt(expiresAt time.Time) TokenOption {
	return func(t *PersonalAccessToken) {
		t.ExpiresAt = &expiresAt
	}
}

// CreateToken issues a personal access token named name for user, such as
// "iPhone" or "deploy script". The plain-text token has Laravel Sanctum's
// "{id}|{secret}" form, so tokens move freely between PHP and Go applications
// that share the database.
func CreateToken[U auth.Authenticatable](ctx context.Context, user *U, name string, options ...TokenOption) (NewAccessToken, error) {
	id, err := tokenableID(user)
	if err != nil {
		return NewAccessToken{}, err
	}

	s := from[U](ctx)
	secret, err := generateSecret(s.cfg.TokenPrefix)
	if err != nil {
		return NewAccessToken{}, err
	}

	token := PersonalAccessToken{
		TokenableType: s.cfg.TokenableType,
		TokenableID:   id,
		Name:          name,
		Token:         hashSecret(secret),
	}
	WithAbilities(AllAbilities)(&token)
	for _, option := range options {
		option(&token)
	}

	if err := model.Create(ctx, &token); err != nil {
		return NewAccessToken{}, fmt.Errorf("sanctum: storing the token: %w", err)
	}

	return NewAccessToken{
		AccessToken:    token,
		PlainTextToken: strconv.FormatInt(token.ID, 10) + "|" + secret,
	}, nil
}

// FindToken returns the token that plainText names, or nil if no token
// matches. It accepts the "{id}|{secret}" form that [CreateToken] returns, and
// a bare secret, as Laravel Sanctum does.
//
// FindToken doesn't check the token's expiration or who it belongs to.
func FindToken(ctx context.Context, plainText string) (*PersonalAccessToken, error) {
	idText, secret, hasID := strings.Cut(plainText, "|")
	if !hasID {
		return found(model.Query[PersonalAccessToken]().WhereEq("token", hashSecret(plainText)).First(ctx))
	}

	id, err := strconv.ParseInt(idText, 10, 64)
	if err != nil {
		return nil, nil
	}
	token, err := found(model.Find[PersonalAccessToken](ctx, id))
	if token == nil || err != nil {
		return nil, err
	}

	// Compare in constant time, so the response time doesn't reveal how much
	// of a guessed secret matched.
	if subtle.ConstantTimeCompare([]byte(token.Token), []byte(hashSecret(secret))) != 1 {
		return nil, nil
	}

	return token, nil
}

// found turns a query's not-found error into a nil token.
func found(token PersonalAccessToken, err error) (*PersonalAccessToken, error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("sanctum: finding the token: %w", err)
	}

	return &token, nil
}

// secretLength is how many random characters a secret holds, as in Laravel
// Sanctum: 40 characters of 62 kinds carry about 238 bits of entropy.
const secretLength = 40

const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// generateSecret returns prefix, 40 random letters and digits, and the
// CRC32 checksum of those characters in hex. The checksum lets secret scanners
// tell a real token from a random string without asking the application.
func generateSecret(prefix string) (string, error) {
	entropy := make([]byte, 0, secretLength)
	buf := make([]byte, secretLength*2)
	for len(entropy) < secretLength {
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("sanctum: reading random bytes: %w", err)
		}
		for _, b := range buf {
			// Skip the bytes past the last whole multiple of 62, so every
			// character is equally likely.
			if b >= 248 || len(entropy) == secretLength {
				continue
			}
			entropy = append(entropy, alphabet[int(b)%len(alphabet)])
		}
	}

	return fmt.Sprintf("%s%s%08x", prefix, entropy, crc32.ChecksumIEEE(entropy)), nil
}

// hashSecret returns the SHA-256 hash that the token column stores. A long
// random secret needs no slow password hash, and a fast hash lets the
// database look a token up by it.
func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))

	return hex.EncodeToString(sum[:])
}
