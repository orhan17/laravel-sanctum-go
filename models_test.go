package sanctum_test

import (
	"context"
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

// Admin is a second model that issues tokens. Its key is unsigned.
type Admin struct {
	ID        uint64    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (a Admin) AuthIdentifier() string    { return strconv.FormatUint(a.ID, 10) }
func (a Admin) AuthPassword() string      { return "" }
func (a Admin) AuthRememberToken() string { return "" }

func createAdminsTable(ctx context.Context) error {
	return schema.Create(ctx, "admins", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Timestamps()
	})
}

// newTwoModelApp builds an application where users and admins both issue
// tokens, with a route for each.
func newTwoModelApp(t testing.TB) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{sanctum.New[User](), sanctum.Tokenable[Admin]()},
		Migrations: []db.Migration{
			{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
			{Name: "0001_01_01_000001_create_admins_table", Run: createAdminsTable},
		},
		Routes: laravel.Routes{
			API: func(route *routing.Router, _ *config.Config) {
				route.Middleware(sanctum.Auth[User]()).Get("/me", me)
				route.Middleware(sanctum.Auth[Admin]()).Get("/admin", func(r *web.Request) *web.Response {
					return web.Text("admin " + r.User[Admin]().Name)
				})
			},
		},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.RefreshDatabase)
}

// Laravel Sanctum serves any number of models from one table. Installing the
// package for a second model must not register the migration and the command
// twice, and each model's tokens authenticate only that model.
func TestTwoModelsShareTheTokensTable(t *testing.T) {
	client := newTwoModelApp(t)
	ctx := client.Context()

	user := createUser(t, client, "Taylor")
	admin := Admin{Name: "Root"}
	if err := model.Create(ctx, &admin); err != nil {
		t.Fatal(err)
	}
	if uint64(user.ID) != admin.ID {
		t.Fatalf("the user is %d and the admin %d: the test needs the same ID", user.ID, admin.ID)
	}

	adminToken, err := sanctum.CreateToken(ctx, &admin, "console")
	if err != nil {
		t.Fatal(err)
	}
	if adminToken.AccessToken.TokenableType != "admin" {
		t.Fatalf("the admin's token names %q", adminToken.AccessToken.TokenableType)
	}
	userToken := issue(t, client, &user)

	client.WithToken(adminToken.PlainTextToken).GetJSON("/api/admin").AssertOK().AssertSee("admin Root")
	client.WithToken(userToken).GetJSON("/api/me").AssertOK()
	client.WithToken(adminToken.PlainTextToken).GetJSON("/api/me").AssertUnauthorized()
	client.WithToken(userToken).GetJSON("/api/admin").AssertUnauthorized()

	client.Command("sanctum:prune-expired").AssertSuccessful()
}
