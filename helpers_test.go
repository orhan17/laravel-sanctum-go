package sanctum_test

import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	sanctum "github.com/orhan17/laravel-sanctum-go"
)

// User is the user model the tests issue tokens for.
type User struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Password  string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AuthIdentifier, AuthPassword and AuthRememberToken implement auth.Authenticatable.
func (u User) AuthIdentifier() string    { return strconv.FormatInt(u.ID, 10) }
func (u User) AuthPassword() string      { return u.Password }
func (u User) AuthRememberToken() string { return "" }

func createUsersTable(ctx context.Context) error {
	return schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("password").Default("")
		table.Timestamps()
	})
}

// me answers with who made the request, how, and whether they may write.
func me(r *web.Request) *web.Response {
	via := "session"
	if token := sanctum.CurrentToken(r); token != nil {
		via = "token " + token.Name
	}

	return web.Text(fmt.Sprintf("%s via %s, posts:write=%v", r.User[User]().Name, via, sanctum.TokenCan(r, "posts:write")))
}

func ok(r *web.Request) *web.Response {
	return web.Text("ok")
}

// newApp builds an application with the package, a users table, and API
// routes behind the package's middleware.
func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return newAppWith(t, sanctum.New[User](), with...)
}

func newAppWith(t testing.TB, pkg *sanctum.Sanctum[User], with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{pkg},
		Migrations: []db.Migration{{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable}},
		Routes: laravel.Routes{
			API: func(route *routing.Router, _ *config.Config) {
				route.Middleware(sanctum.Auth[User]()).Group(func(route *routing.Router) {
					route.Get("/me", me)
					route.Middleware(sanctum.Abilities("posts:read", "posts:write")).Get("/all", ok)
					route.Middleware(sanctum.AnyAbility("posts:read", "posts:write")).Get("/any", ok)
					route.Middleware(sanctum.AnyAbility()).Get("/none", ok)
				})
			},
		},
	}, with...)
}

// createUser stores a user named name.
func createUser(t testing.TB, client *laraveltest.Client, name string) User {
	t.Helper()

	user := User{Name: name}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}

	return user
}

// issue creates a token for user and returns its plain-text value.
func issue(t testing.TB, client *laraveltest.Client, user *User, options ...sanctum.TokenOption) string {
	t.Helper()

	issued, err := sanctum.CreateToken(client.Context(), user, "cli", options...)
	if err != nil {
		t.Fatal(err)
	}

	return issued.PlainTextToken
}
