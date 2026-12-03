package sanctum

import (
	"context"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/web"
)

// ErrMissingAbility answers a request whose token lacks an ability that a
// route needs, with a 403.
var ErrMissingAbility error = &web.Error{Status: http.StatusForbidden, Message: "Invalid ability provided."}

// TokenCan reports whether the request in ctx may use ability. A request
// authenticated by a token may use the abilities the token grants. A request
// authenticated by the session may use every ability, as Laravel Sanctum's
// transient tokens do, because the user is in the application itself.
func TokenCan(ctx context.Context, ability string) bool {
	if token := CurrentToken(ctx); token != nil {
		return token.Can(ability)
	}

	return auth.ID(ctx) != ""
}

// Abilities returns middleware that lets a request through only when it may
// use every one of abilities. Put it after [Auth].
func Abilities(abilities ...string) web.Middleware {
	return checkAbilities{abilities: abilities, all: true}
}

// AnyAbility returns middleware that lets a request through when it may use
// at least one of abilities. Put it after [Auth]. With no abilities, it lets
// no request through.
func AnyAbility(abilities ...string) web.Middleware {
	return checkAbilities{abilities: abilities}
}

type checkAbilities struct {
	abilities []string
	all       bool
}

func (m checkAbilities) Handle(r *web.Request, next web.Next) *web.Response {
	if auth.ID(r) == "" {
		return web.Fail(auth.ErrUnauthenticated)
	}

	for _, ability := range m.abilities {
		can := TokenCan(r, ability)
		if m.all && !can {
			return web.Fail(ErrMissingAbility)
		}
		if !m.all && can {
			return next(r)
		}
	}
	// As in Laravel Sanctum, AnyAbility with no abilities lets nobody
	// through, so a route whose list came out empty isn't left open.
	if !m.all {
		return web.Fail(ErrMissingAbility)
	}

	return next(r)
}
