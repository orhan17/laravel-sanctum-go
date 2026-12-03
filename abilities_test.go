package sanctum_test

import (
	"testing"

	sanctum "github.com/orhan17/laravel-sanctum-go"
)

func TestAbilitiesNeedsEveryAbility(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "Taylor")

	client.WithToken(issue(t, client, &user, sanctum.WithAbilities("posts:read", "posts:write"))).GetJSON("/api/all").AssertOK()
	client.WithToken(issue(t, client, &user)).GetJSON("/api/all").AssertOK()
	client.WithToken(issue(t, client, &user, sanctum.WithAbilities("posts:read"))).GetJSON("/api/all").AssertForbidden()
	client.GetJSON("/api/all").AssertUnauthorized()
}

func TestAnyAbilityNeedsOneAbility(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "Taylor")

	client.WithToken(issue(t, client, &user, sanctum.WithAbilities("posts:write"))).GetJSON("/api/any").AssertOK()
	client.WithToken(issue(t, client, &user, sanctum.WithAbilities("users:read"))).GetJSON("/api/any").AssertForbidden()
	client.WithToken(issue(t, client, &user, sanctum.WithAbilities())).GetJSON("/api/any").AssertForbidden()
}

// A route whose list of abilities came out empty, such as from a config
// slice, must not be left open: AnyAbility() lets nobody through, as Laravel
// Sanctum's CheckForAnyAbility does.
func TestAnyAbilityWithoutAbilitiesLetsNobodyThrough(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "Taylor")

	client.WithToken(issue(t, client, &user)).GetJSON("/api/none").AssertForbidden()
}

func TestTokenCanReadsTheCurrentToken(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "Taylor")

	client.WithToken(issue(t, client, &user, sanctum.WithAbilities("posts:write"))).GetJSON("/api/me").AssertOK().AssertSee("posts:write=true")
	client.WithToken(issue(t, client, &user, sanctum.WithAbilities("posts:read"))).GetJSON("/api/me").AssertOK().AssertSee("posts:write=false")
}

func TestTokenCanIsFalseForAGuest(t *testing.T) {
	if sanctum.TokenCan(t.Context(), "posts:read") {
		t.Fatal("a context without a user may use an ability")
	}
	if sanctum.CurrentToken(t.Context()) != nil {
		t.Fatal("a context without a token has a current token")
	}
}
