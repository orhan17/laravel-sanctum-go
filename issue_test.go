package sanctum_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	sanctum "github.com/orhan17/laravel-sanctum-go"
)

var plainTextToken = regexp.MustCompile(`^(\d+)\|([A-Za-z0-9]{40})([0-9a-f]{8})$`)

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))

	return hex.EncodeToString(sum[:])
}

func TestCreateTokenIssuesASanctumToken(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	user := User{ID: 42}

	issued, err := sanctum.CreateToken(ctx, &user, "laptop")
	if err != nil {
		t.Fatal(err)
	}

	m := plainTextToken.FindStringSubmatch(issued.PlainTextToken)
	if m == nil {
		t.Fatalf("got the token %q, want {id}|{40 letters and digits}{crc32}", issued.PlainTextToken)
	}
	if m[1] != fmt.Sprint(issued.AccessToken.ID) {
		t.Fatalf("got the id %s in the token, want %d", m[1], issued.AccessToken.ID)
	}
	if want := fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(m[2]))); m[3] != want {
		t.Fatalf("got the checksum %s, want %s, the crc32b of the random part", m[3], want)
	}

	stored, err := model.Find[sanctum.PersonalAccessToken](ctx, issued.AccessToken.ID)
	if err != nil {
		t.Fatal(err)
	}
	secret := m[2] + m[3]
	if stored.Token != sha256Hex(secret) {
		t.Fatal("the token column doesn't hold the SHA-256 hash of the secret")
	}
	if strings.Contains(stored.Token, secret) {
		t.Fatal("the token column holds the secret itself")
	}
	if stored.TokenableType != "user" || stored.TokenableID != 42 || stored.Name != "laptop" {
		t.Fatalf("got the row %+v, want the laptop token of user 42", stored)
	}
	if !slices.Equal(stored.AbilityList(), []string{"*"}) {
		t.Fatalf("got abilities %v, want [*] by default", stored.AbilityList())
	}
	if stored.ExpiresAt != nil {
		t.Fatalf("got an expiration date %v, want none by default", stored.ExpiresAt)
	}
}

func TestCreateTokenTakesAbilitiesAndAnExpirationDate(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	expiresAt := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)

	issued, err := sanctum.CreateToken(ctx, &User{ID: 1}, "deploy",
		sanctum.WithAbilities("deploy:run", "logs:read"),
		sanctum.ExpiresAt(expiresAt),
	)
	if err != nil {
		t.Fatal(err)
	}

	stored, err := model.Find[sanctum.PersonalAccessToken](ctx, issued.AccessToken.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stored.AbilityList(), []string{"deploy:run", "logs:read"}) {
		t.Fatalf("got abilities %v, want [deploy:run logs:read]", stored.AbilityList())
	}
	if stored.Can("users:delete") {
		t.Fatal("a limited token grants an ability it wasn't given")
	}
	if stored.ExpiresAt == nil || !stored.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("got the expiration date %v, want %v", stored.ExpiresAt, expiresAt)
	}
}

func TestTheTokenPrefixStartsTheSecret(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"SANCTUM_TOKEN_PREFIX": "acme_"}))

	issued, err := sanctum.CreateToken(client.Context(), &User{ID: 1}, "cli")
	if err != nil {
		t.Fatal(err)
	}

	_, secret, _ := strings.Cut(issued.PlainTextToken, "|")
	if !strings.HasPrefix(secret, "acme_") || len(secret) != len("acme_")+48 {
		t.Fatalf("got the secret %q, want acme_ and 48 characters", secret)
	}
	// As in Laravel Sanctum, the checksum covers the random part only.
	random, sum := secret[len("acme_"):len(secret)-8], secret[len(secret)-8:]
	if want := fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(random))); sum != want {
		t.Fatalf("got the checksum %s, want %s", sum, want)
	}

	found, err := sanctum.FindToken(client.Context(), issued.PlainTextToken)
	if err != nil || found == nil {
		t.Fatalf("FindToken didn't find a prefixed token: %v", err)
	}
}

func TestFindToken(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()

	issued, err := sanctum.CreateToken(ctx, &User{ID: 5}, "phone")
	if err != nil {
		t.Fatal(err)
	}
	id, secret, _ := strings.Cut(issued.PlainTextToken, "|")
	// The same secret with its last character changed.
	last := byte('a')
	if secret[len(secret)-1] == 'a' {
		last = 'b'
	}
	wrong := secret[:len(secret)-1] + string(last)

	tests := []struct {
		name  string
		token string
		found bool
	}{
		{"the id and the secret", issued.PlainTextToken, true},
		{"the secret alone", secret, true},
		{"a wrong secret", id + "|" + wrong, false},
		{"another token's id", "999|" + secret, false},
		{"an id that isn't a number", "abc|" + secret, false},
		{"an empty token", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token, err := sanctum.FindToken(ctx, tt.token)
			if err != nil {
				t.Fatal(err)
			}
			if got := token != nil; got != tt.found {
				t.Fatalf("found = %v, want %v", got, tt.found)
			}
			if token != nil && token.ID != issued.AccessToken.ID {
				t.Fatalf("got the token %d, want %d", token.ID, issued.AccessToken.ID)
			}
		})
	}
}

// A token row that Laravel Sanctum's PHP code wrote holds the SHA-256 hash of
// the secret, and its plain-text token is "{id}|{secret}". FindToken must
// accept it.
func TestFindTokenAcceptsATokenIssuedByPHP(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()

	// Computed with PHP, the way Laravel Sanctum does it:
	//   $secret = $entropy . hash('crc32b', $entropy);
	//   $hash = hash('sha256', $secret);
	const (
		secret = "Zx8kQ2mN7vB4tR9wL1pS6dF3gH5jK0cV2bN8mQ4w90225ff2"
		hash   = "18b46817a6e92469c6ee735ca1e9cf1ee3f4e198f8502222f8a4982500e8187a"
	)
	row := sanctum.PersonalAccessToken{TokenableType: "user", TokenableID: 3, Name: "from php", Token: hash}
	if err := model.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}

	token, err := sanctum.FindToken(ctx, fmt.Sprintf("%d|%s", row.ID, secret))
	if err != nil {
		t.Fatal(err)
	}
	if token == nil || token.Name != "from php" {
		t.Fatalf("got %+v, want the token PHP issued", token)
	}
	if !plainTextToken.MatchString(fmt.Sprintf("%d|%s", row.ID, secret)) {
		t.Fatal("a PHP token doesn't match the format CreateToken issues")
	}
}

func TestSecretsAreUnique(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()

	seen := map[string]bool{}
	for range 200 {
		issued, err := sanctum.CreateToken(ctx, &User{ID: 1}, "load")
		if err != nil {
			t.Fatal(err)
		}
		_, secret, _ := strings.Cut(issued.PlainTextToken, "|")
		if seen[secret] {
			t.Fatalf("the secret %s was issued twice", secret)
		}
		seen[secret] = true
	}
}
