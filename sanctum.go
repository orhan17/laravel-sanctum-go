// Package sanctum is a port of Laravel Sanctum to Laravel Go: personal access
// tokens with abilities for API clients, on top of the session authentication
// that Laravel Go already provides for SPAs.
package sanctum

import (
	"cmp"
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/model"

	"github.com/orhan17/laravel-sanctum-go/migrations"
)

// Config is the package's settings.
type Config struct {
	// TokenPrefix starts the secret of every new token, like "myapp_", so
	// secret scanners such as GitHub's can recognize a leaked token.
	// SANCTUM_TOKEN_PREFIX sets it, and it is empty unless set.
	TokenPrefix string
	// Expiration is how long a token works after it was created, on top of
	// each token's own expiration date. SANCTUM_EXPIRATION sets it in
	// minutes, and tokens don't expire by age unless it is set.
	Expiration time.Duration
	// TokenableType is what the tokenable_type column holds for the user
	// model. It defaults to model.MorphName, such as "user", which honors a
	// MorphName method on the model. A database shared with a PHP
	// application that has no morph map needs the PHP class here, such as
	// `App\Models\User`.
	TokenableType string
	// StatefulDomains are the hosts, with their ports, of the first-party SPA
	// that [Sanctum.StatefulAPI] gives the session to, such as
	// "app.example.com" or "*.example.com". SANCTUM_STATEFUL_DOMAINS sets
	// them as a comma-separated list. They default to localhost,
	// localhost:3000, 127.0.0.1, 127.0.0.1:8000, ::1 and the host of APP_URL.
	StatefulDomains []string
}

// UserFinder finds the user a token belongs to. auth.ModelUsers and the
// application's own auth.Users implement it.
type UserFinder[U auth.Authenticatable] interface {
	Find(ctx context.Context, id string) (*U, error)
}

// Sanctum is the package. Install it with laravel.Options.Packages. The type
// parameter is the application's user model.
type Sanctum[U auth.Authenticatable] struct {
	// another is set on the package of a second user model, which leaves
	// the table and the command to the main one.
	another bool
	// stateful is set by StatefulAPI.
	stateful  bool
	configure []func(cfg *Config)
	cfg       Config
	users     UserFinder[U]
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment.
func New[U auth.Authenticatable](configure ...func(cfg *Config)) *Sanctum[U] {
	return &Sanctum[U]{configure: configure, users: auth.ModelUsers[U]{}}
}

// Tokenable returns the package for another model that issues tokens, such
// as an Admin next to the User that [New] installs the package for. It shares
// the tokens table and the sanctum:prune-expired command with that package,
// so install both:
//
//	Packages: []laravel.Package{sanctum.New[models.User](), sanctum.Tokenable[models.Admin]()},
//
// Protect the admin routes with Auth[models.Admin]. A token of one model
// never authenticates the other, even for the same ID, because each token
// names its model in tokenable_type.
func Tokenable[U auth.Authenticatable](configure ...func(cfg *Config)) *Sanctum[U] {
	s := New[U](configure...)
	s.another = true

	return s
}

// WithUsers makes the package load each token's user with users, such as the
// auth.Users type that the application registers in laravel.Options.Users,
// so a user it hides (like a suspended account) can't use their tokens
// either. Without it, the package loads users with model.Find.
func (s *Sanctum[U]) WithUsers(users UserFinder[U]) *Sanctum[U] {
	s.users = users

	return s
}

// Register installs the package in an application.
func (s *Sanctum[U]) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		TokenPrefix:     env.String("SANCTUM_TOKEN_PREFIX", ""),
		Expiration:      time.Duration(env.Int("SANCTUM_EXPIRATION", 0)) * time.Minute,
		StatefulDomains: statefulDomains(env, app.Config().App.URL),
	}
	for _, change := range s.configure {
		change(&cfg)
	}
	cfg.TokenableType = cmp.Or(cfg.TokenableType, model.MorphName[U]())
	s.cfg = cfg

	app.Services(s)
	if !s.another {
		app.Migrations(migrations.All...)
		app.Commands(&PruneExpired{expiration: cfg.Expiration})
	}
	if s.stateful {
		s.registerStateful(app)
	}

	return nil
}

// Config returns the settings the package started with.
func (s *Sanctum[U]) Config() Config {
	return s.cfg
}

// from returns the package that ctx's application installed for the user
// type U. It panics if the application didn't list the package.
func from[U auth.Authenticatable](ctx context.Context) *Sanctum[U] {
	return laravel.ServicesOf[*Sanctum[U]](ctx)
}

var _ laravel.Package = (*Sanctum[checkUser])(nil)

// checkUser is a user type for the check above.
type checkUser struct{}

func (checkUser) AuthIdentifier() string    { return "" }
func (checkUser) AuthPassword() string      { return "" }
func (checkUser) AuthRememberToken() string { return "" }
