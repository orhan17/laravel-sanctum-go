// Package sanctum is a port of Laravel Sanctum to Laravel Go: personal access
// tokens with abilities for API clients, on top of the session authentication
// that Laravel Go already provides for SPAs.
package sanctum

import (
	"context"

	laravel "go.laravel.com"

	"github.com/orhan17/laravel-sanctum-go/migrations"
)

// Config is the package's settings.
type Config struct {
	// TokenPrefix starts the secret of every new token, like "myapp_", so
	// secret scanners such as GitHub's can recognize a leaked token.
	// SANCTUM_TOKEN_PREFIX sets it, and it is empty unless set.
	TokenPrefix string
}

// Sanctum is the package. Install it with laravel.Options.Packages. The type
// parameter is the application's user model.
type Sanctum[U any] struct {
	configure []func(cfg *Config)
	cfg       Config
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment.
func New[U any](configure ...func(cfg *Config)) *Sanctum[U] {
	return &Sanctum[U]{configure: configure}
}

// Register installs the package in an application.
func (s *Sanctum[U]) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		TokenPrefix: env.String("SANCTUM_TOKEN_PREFIX", ""),
	}
	for _, change := range s.configure {
		change(&cfg)
	}
	s.cfg = cfg

	app.Services(s)
	app.Migrations(migrations.All...)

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
