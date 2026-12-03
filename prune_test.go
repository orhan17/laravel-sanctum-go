package sanctum_test

import (
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	sanctum "github.com/orhan17/laravel-sanctum-go"
)

func tokenNames(t *testing.T, client *laraveltest.Client) map[string]bool {
	t.Helper()

	tokens, err := model.Query[sanctum.PersonalAccessToken]().Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, token := range tokens {
		names[token.Name] = true
	}

	return names
}

func TestPruneExpiredDeletesTokensPastTheirDate(t *testing.T) {
	client := newApp(t).Freeze()
	user := createUser(t, client, "Taylor")
	now := time.Now()
	for name, expiresAt := range map[string]time.Time{
		"expired two days ago": now.Add(-48 * time.Hour),
		"expired an hour ago":  now.Add(-time.Hour),
		"still valid":          now.Add(time.Hour),
	} {
		if _, err := sanctum.CreateToken(client.Context(), &user, name, sanctum.ExpiresAt(expiresAt)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := sanctum.CreateToken(client.Context(), &user, "never expires"); err != nil {
		t.Fatal(err)
	}

	client.Command("sanctum:prune-expired").AssertSuccessful().AssertErrorOutputContains("Pruned 1 token expired for more than 24 hours.")

	names := tokenNames(t, client)
	if names["expired two days ago"] || !names["expired an hour ago"] || !names["still valid"] || !names["never expires"] {
		t.Fatalf("got tokens %v after pruning, want only the one expired two days ago gone", names)
	}

	client.Command("sanctum:prune-expired --hours=0").AssertSuccessful()
	if names := tokenNames(t, client); names["expired an hour ago"] || !names["still valid"] {
		t.Fatalf("got tokens %v after pruning with --hours=0, want the expired token gone", names)
	}
}

func TestPruneExpiredDeletesTokensOlderThanSanctumExpiration(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"SANCTUM_EXPIRATION": "60"}))
	user := createUser(t, client, "Taylor")
	if _, err := sanctum.CreateToken(client.Context(), &user, "old"); err != nil {
		t.Fatal(err)
	}

	// An hour of lifetime and a day of retention after it.
	later := client.Travel(24*time.Hour + 30*time.Minute)
	later.Command("sanctum:prune-expired").AssertSuccessful()
	if !tokenNames(t, later)["old"] {
		t.Fatal("a token was pruned before its retention ended")
	}

	later = client.Travel(26 * time.Hour)
	later.Command("sanctum:prune-expired").AssertSuccessful()
	if tokenNames(t, later)["old"] {
		t.Fatal("a token older than its lifetime and retention wasn't pruned")
	}
}

func TestPruneExpiredRejectsNegativeHours(t *testing.T) {
	newApp(t).Command("sanctum:prune-expired --hours=-1").AssertFailed()
}
