package sanctum_test

import (
	"strconv"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	sanctum "github.com/orhan17/laravel-sanctum-go"
)

// newSPAApp builds an application whose API routes are stateful for its
// SPA, with a web route that logs a user in through the session and answers
// with the session's CSRF token.
func newSPAApp(t testing.TB, env map[string]string) *laraveltest.Client {
	t.Helper()

	env["DATABASE_URL"] = "sqlite::memory:"

	return laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{sanctum.New[User]().StatefulAPI()},
		Migrations: []db.Migration{{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable}},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[User]{})
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/login/{id}", func(r *web.Request) *web.Response {
					user, err := model.Find[User](r, r.PathValue("id"))
					if err != nil {
						return web.Fail(err)
					}
					if err := auth.Login(r, &user, false); err != nil {
						return web.Fail(err)
					}

					return web.Text(r.Session().Token())
				})
			},
			API: func(route *routing.Router, _ *config.Config) {
				route.Middleware(sanctum.Auth[User]()).Group(func(route *routing.Router) {
					route.Get("/me", me)
					route.Post("/posts", ok)
				})
			},
		},
	}, laraveltest.Env(env), laraveltest.RefreshDatabase)
}

// An SPA logs in on a web route and then calls the API with the session
// cookie. Its requests come from its own page, so they get the session,
// while a request from anywhere else stays stateless.
func TestStatefulAPIGivesTheSPAItsSession(t *testing.T) {
	client := newSPAApp(t, map[string]string{"APP_URL": "https://app.example.com"})
	user := createUser(t, client, "Taylor")
	client.Get("/login/" + strconv.FormatInt(user.ID, 10)).AssertOK()

	client.WithHeader("Referer", "http://localhost:3000/dashboard").GetJSON("/api/me").AssertOK().AssertSee("Taylor via session")
	client.WithHeader("Origin", "https://app.example.com").GetJSON("/api/me").AssertOK()
	client.WithHeader("Referer", "https://APP.example.com/").GetJSON("/api/me").AssertOK()

	client.GetJSON("/api/me").AssertUnauthorized()
	client.WithHeader("Referer", "https://evil.example/").GetJSON("/api/me").AssertUnauthorized()
	client.WithHeader("Origin", "http://localhost:3001").GetJSON("/api/me").AssertUnauthorized()
}

// The session brings the CSRF check with it: a write from the SPA needs the
// session's token, while a mobile app with a bearer token needs none.
func TestStatefulAPIChecksCSRFForTheSession(t *testing.T) {
	client := newSPAApp(t, map[string]string{})
	user := createUser(t, client, "Taylor")
	csrf := client.Get("/login/" + strconv.FormatInt(user.ID, 10)).AssertOK().Body

	spa := client.WithHeader("Referer", "http://localhost:3000/").WithHeader("Sec-Fetch-Site", "same-site")
	spa.PostJSON("/api/posts", nil).AssertStatus(403).AssertHeader("X-CSRF-Error", "token-mismatch")
	spa.WithHeader("X-CSRF-TOKEN", csrf).PostJSON("/api/posts", nil).AssertOK()

	token := issue(t, client, &user)
	client.NewBrowser().WithHeader("Sec-Fetch-Site", "cross-site").WithToken(token).PostJSON("/api/posts", nil).AssertOK()
}

func TestTheCSRFCookieRoute(t *testing.T) {
	client := newSPAApp(t, map[string]string{})

	client.Get("/sanctum/csrf-cookie").AssertNoContent().AssertCookiePresent("XSRF-TOKEN")
}

func TestStatefulDomainsComeFromTheEnvironment(t *testing.T) {
	client := newSPAApp(t, map[string]string{"SANCTUM_STATEFUL_DOMAINS": "*.example.com, spa.test"})
	user := createUser(t, client, "Taylor")
	client.Get("/login/" + strconv.FormatInt(user.ID, 10)).AssertOK()

	client.WithHeader("Origin", "https://app.example.com").GetJSON("/api/me").AssertOK()
	client.WithHeader("Origin", "https://spa.test").GetJSON("/api/me").AssertOK()
	client.WithHeader("Origin", "http://localhost:3000").GetJSON("/api/me").AssertUnauthorized()
}

// Without StatefulAPI, the API stays stateless, as in Laravel Go.
func TestTheAPIIsStatelessByDefault(t *testing.T) {
	client := newApp(t)

	client.Get("/sanctum/csrf-cookie").AssertNotFound()
}
