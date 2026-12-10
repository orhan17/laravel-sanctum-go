package sanctum_test

import (
	"math"
	"slices"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	sanctum "github.com/orhan17/laravel-sanctum-go"
)

func abilities(list ...string) *db.JSON[[]string] {
	v := db.NewJSON(list)

	return &v
}

func TestTheMigrationCreatesTheTokensTable(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()

	user := User{ID: 7}
	other := User{ID: 8}
	for _, token := range []sanctum.PersonalAccessToken{
		{TokenableType: "user", TokenableID: 7, Name: "laptop", Token: "hash-1", Abilities: abilities("posts:read")},
		{TokenableType: "user", TokenableID: 7, Name: "phone", Token: "hash-2"},
		{TokenableType: "user", TokenableID: 8, Name: "other", Token: "hash-3"},
	} {
		if err := model.Create(ctx, &token); err != nil {
			t.Fatalf("creating the %s token: %v", token.Name, err)
		}
	}

	tokens, err := sanctum.Tokens(ctx, &user)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, token := range tokens {
		names = append(names, token.Name)
	}
	if !slices.Equal(names, []string{"phone", "laptop"}) {
		t.Fatalf("got tokens %v, want [phone laptop]", names)
	}
	if got := tokens[1].AbilityList(); !slices.Equal(got, []string{"posts:read"}) {
		t.Fatalf("got abilities %v after a round trip, want [posts:read]", got)
	}
	if tokens[0].Abilities != nil {
		t.Fatalf("got abilities %v for a NULL column, want nil", tokens[0].Abilities)
	}

	others, err := sanctum.Tokens(ctx, &other)
	if err != nil {
		t.Fatal(err)
	}
	if len(others) != 1 || others[0].Name != "other" {
		t.Fatalf("got %+v for the other user, want only their token", others)
	}
}

func TestTokenAbilities(t *testing.T) {
	tests := []struct {
		name      string
		abilities *db.JSON[[]string]
		ability   string
		want      bool
	}{
		{"a listed ability", abilities("posts:read", "posts:write"), "posts:write", true},
		{"an ability that isn't listed", abilities("posts:read"), "posts:write", false},
		{"the wildcard grants everything", abilities("*"), "posts:delete", true},
		{"no abilities", abilities(), "posts:read", false},
		{"a NULL column", nil, "posts:read", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := sanctum.PersonalAccessToken{Abilities: tt.abilities}
			if got := token.Can(tt.ability); got != tt.want {
				t.Fatalf("Can(%q) = %v, want %v", tt.ability, got, tt.want)
			}
			if got := token.Cant(tt.ability); got == tt.want {
				t.Fatalf("Cant(%q) = %v, want %v", tt.ability, got, !tt.want)
			}
		})
	}
}

func TestTokenExpiration(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Minute), now.Add(time.Minute)

	if (&sanctum.PersonalAccessToken{}).Expired(now) {
		t.Fatal("a token without an expiration date expired")
	}
	if !(&sanctum.PersonalAccessToken{ExpiresAt: &past}).Expired(now) {
		t.Fatal("a token whose date has passed didn't expire")
	}
	if !(&sanctum.PersonalAccessToken{ExpiresAt: &now}).Expired(now) {
		t.Fatal("a token didn't expire at its exact expiration time")
	}
	if (&sanctum.PersonalAccessToken{ExpiresAt: &future}).Expired(now) {
		t.Fatal("a token expired before its date")
	}
}

// Account is a user with a string key.
type Account struct {
	ID string `db:",ulid"`
}

func (a Account) AuthIdentifier() string    { return a.ID }
func (a Account) AuthPassword() string      { return "" }
func (a Account) AuthRememberToken() string { return "" }

func TestTokensNeedAnIntegerUserKey(t *testing.T) {
	_, err := sanctum.Tokens(t.Context(), &Account{ID: "01J"})
	if err == nil {
		t.Fatal("got no error for a user with a string key")
	}
}

func TestAnUnsignedKeyMustFitTheColumn(t *testing.T) {
	_, err := sanctum.Tokens(t.Context(), &Admin{ID: math.MaxUint64})
	if err == nil {
		t.Fatal("got no error for a key past the tokenable_id column")
	}
}
