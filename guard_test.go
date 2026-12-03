package sanctum_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	sanctum "github.com/orhan17/laravel-sanctum-go"
)

func TestABearerTokenAuthenticatesItsUser(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "Taylor")
	token := issue(t, client, &user, sanctum.WithAbilities("posts:read"))

	client.WithToken(token).GetJSON("/api/me").AssertOK().AssertSee("Taylor via token cli, posts:write=false")
}

func TestRequestsWithoutAValidTokenAreUnauthorized(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "Taylor")
	token := issue(t, client, &user)

	client.GetJSON("/api/me").AssertUnauthorized()
	client.WithToken("not-a-token").GetJSON("/api/me").AssertUnauthorized()
	client.WithToken(token + "x").GetJSON("/api/me").AssertUnauthorized()
}

func TestASessionUserNeedsNoToken(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "Taylor")

	// A user logged in another way, such as with the session, may use every
	// ability, as with Laravel Sanctum's transient tokens.
	client.ActingAs(&user).GetJSON("/api/me").AssertOK().AssertSee("Taylor via session, posts:write=true")
	client.ActingAs(&user).GetJSON("/api/all").AssertOK()
}

func TestATokenStopsAtItsExpirationDate(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "Taylor")
	token := issue(t, client, &user, sanctum.ExpiresAt(time.Now().Add(time.Hour)))

	client.WithToken(token).GetJSON("/api/me").AssertOK()
	client.Travel(2 * time.Hour).WithToken(token).GetJSON("/api/me").AssertUnauthorized()
}

func TestSanctumExpirationLimitsATokensAge(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"SANCTUM_EXPIRATION": "60"}))
	user := createUser(t, client, "Taylor")
	token := issue(t, client, &user)

	client.Travel(59 * time.Minute).WithToken(token).GetJSON("/api/me").AssertOK()
	client.Travel(61 * time.Minute).WithToken(token).GetJSON("/api/me").AssertUnauthorized()
}

func TestATokenOfADeletedUserIsUnauthorized(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "Taylor")
	token := issue(t, client, &user)

	if err := model.Delete(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	client.WithToken(token).GetJSON("/api/me").AssertUnauthorized()
}

// suspended hides one user, as an application's auth.Users might hide a
// suspended account.
type suspended struct {
	auth.ModelUsers[User]
	id int64
}

func (s suspended) Find(ctx context.Context, id string) (*User, error) {
	if id == strconv.FormatInt(s.id, 10) {
		return nil, nil
	}

	return s.ModelUsers.Find(ctx, id)
}

func TestWithUsersHidesUsersFromTokens(t *testing.T) {
	client := newAppWith(t, sanctum.New[User]().WithUsers(suspended{id: 1}))
	banned := createUser(t, client, "Banned")
	other := createUser(t, client, "Other")

	client.WithToken(issue(t, client, &banned)).GetJSON("/api/me").AssertUnauthorized()
	client.WithToken(issue(t, client, &other)).GetJSON("/api/me").AssertOK()
}

func TestATokenRecordsWhenItWasLastUsed(t *testing.T) {
	client := newApp(t).Freeze()
	user := createUser(t, client, "Taylor")
	issued, err := sanctum.CreateToken(client.Context(), &user, "cli")
	if err != nil {
		t.Fatal(err)
	}

	lastUsed := func() *time.Time {
		t.Helper()
		token, err := model.Find[sanctum.PersonalAccessToken](client.Context(), issued.AccessToken.ID)
		if err != nil {
			t.Fatal(err)
		}

		return token.LastUsedAt
	}
	if lastUsed() != nil {
		t.Fatal("a new token has a last use")
	}

	client.WithToken(issued.PlainTextToken).GetJSON("/api/me").AssertOK()
	first := lastUsed()
	if first == nil {
		t.Fatal("using the token didn't record its last use")
	}

	// Within a minute, the column isn't written again.
	client.Travel(30 * time.Second).WithToken(issued.PlainTextToken).GetJSON("/api/me").AssertOK()
	if got := lastUsed(); !got.Equal(*first) {
		t.Fatalf("last use moved to %v within a minute of %v", got, first)
	}

	client.Travel(2 * time.Minute).WithToken(issued.PlainTextToken).GetJSON("/api/me").AssertOK()
	if got := lastUsed(); !got.After(*first) {
		t.Fatalf("last use stayed at %v two minutes later", got)
	}
}

// A token that belongs to another kind of model, such as an admin with the
// same ID as a user, must not authenticate the user.
func TestATokenOfAnotherModelTypeIsUnauthorized(t *testing.T) {
	client := newApp(t)
	user := createUser(t, client, "Taylor")

	const secret = "Zx8kQ2mN7vB4tR9wL1pS6dF3gH5jK0cV2bN8mQ4w90225ff2"
	row := sanctum.PersonalAccessToken{TokenableType: "admin", TokenableID: user.ID, Name: "admin", Token: sha256Hex(secret)}
	if err := model.Create(client.Context(), &row); err != nil {
		t.Fatal(err)
	}

	client.WithToken(strconv.FormatInt(row.ID, 10) + "|" + secret).GetJSON("/api/me").AssertUnauthorized()
}

// Laravel Sanctum's PHP code stores the user's class, App\Models\User, in
// tokenable_type. With TokenableType set to it, the guard accepts the PHP
// application's tokens, and the tokens Go issues name the class PHP loads.
func TestTokensSharedWithAPHPApplication(t *testing.T) {
	const class = `App\Models\User`
	client := newAppWith(t, sanctum.New[User](func(cfg *sanctum.Config) { cfg.TokenableType = class }))
	ctx := client.Context()
	user := createUser(t, client, "Taylor")

	const secret = "Zx8kQ2mN7vB4tR9wL1pS6dF3gH5jK0cV2bN8mQ4w90225ff2"
	row := sanctum.PersonalAccessToken{TokenableType: class, TokenableID: user.ID, Name: "php", Token: sha256Hex(secret)}
	if err := model.Create(ctx, &row); err != nil {
		t.Fatal(err)
	}
	client.WithToken(strconv.FormatInt(row.ID, 10) + "|" + secret).GetJSON("/api/me").AssertOK().AssertSee("Taylor via token php")

	issued, err := sanctum.CreateToken(ctx, &user, "go")
	if err != nil {
		t.Fatal(err)
	}
	if issued.AccessToken.TokenableType != class {
		t.Fatalf("the token names %q, want %q", issued.AccessToken.TokenableType, class)
	}
	tokens, err := sanctum.Tokens(ctx, &user)
	if err != nil {
		t.Fatal(err)
	}
	if len(tokens) != 2 {
		t.Fatalf("got %d tokens, want the PHP and the Go one", len(tokens))
	}

	// A token of the Go morph name no longer belongs to the user.
	other := sanctum.PersonalAccessToken{TokenableType: "user", TokenableID: user.ID, Name: "morph", Token: sha256Hex(secret + "x")}
	if err := model.Create(ctx, &other); err != nil {
		t.Fatal(err)
	}
	client.WithToken(strconv.FormatInt(other.ID, 10) + "|" + secret + "x").GetJSON("/api/me").AssertUnauthorized()
}
