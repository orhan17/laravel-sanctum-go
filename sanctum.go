// Package sanctum is a port of Laravel Sanctum to Laravel Go: personal access
// tokens with abilities for API clients, on top of the session authentication
// that Laravel Go already provides for SPAs.
package sanctum

import (
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"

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
}

// UserFinder finds the user a token belongs to. auth.ModelUsers and the
// application's own auth.Users implement it.
type UserFinder[U any] interface {
	Find(ctx context.Context, id string) (*U, error)
}

// Sanctum is the package. Install it with laravel.Options.Packages. The type
// parameter is the application's user model.
type Sanctum[U any] struct {
	configure []func(cfg *Config)
	cfg       Config
	users     UserFinder[U]
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment.
func New[U any](configure ...func(cfg *Config)) *Sanctum[U] {
	return &Sanctum[U]{configure: configure, users: auth.ModelUsers[U]{}}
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
		TokenPrefix: env.String("SANCTUM_TOKEN_PREFIX", ""),
		Expiration:  time.Duration(env.Int("SANCTUM_EXPIRATION", 0)) * time.Minute,
	}
	for _, change := range s.configure {
		change(&cfg)
	}
	s.cfg = cfg

	app.Services(s)
	app.Migrations(migrations.All...)
	app.Commands(&PruneExpired{expiration: cfg.Expiration})

	return nil
}

// Config returns the settings the package started with.
func (s *Sanctum[U]) Config() Config {
	return s.cfg
}

// from returns the package that ctx's application installed for the user
// type U. It panics if the application didn't list the package.
func from[U any](ctx context.Context) *Sanctum[U] {
	return laravel.ServicesOf[*Sanctum[U]](ctx)
}

var _ laravel.Package = (*Sanctum[struct{}])(nil)
