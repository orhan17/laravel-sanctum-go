// Package sanctum is a port of Laravel Sanctum to Laravel Go: personal access
// tokens with abilities for API clients, on top of the session authentication
// that Laravel Go already provides for SPAs.
package sanctum

import (
	laravel "go.laravel.com"

	"github.com/orhan17/laravel-sanctum-go/migrations"
)

// Sanctum is the package. Install it with laravel.Options.Packages. The type
// parameter is the application's user model.
type Sanctum[U any] struct{}

// New returns the package.
func New[U any]() *Sanctum[U] {
	return &Sanctum[U]{}
}

// Register installs the package in an application.
func (s *Sanctum[U]) Register(app *laravel.Registrar) error {
	app.Migrations(migrations.All...)

	return nil
}

var _ laravel.Package = (*Sanctum[struct{}])(nil)
