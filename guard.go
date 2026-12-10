package sanctum

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"
)

// Auth returns middleware that lets a request through when a user is logged
// in with the session, as a single-page application's requests are on web
// routes, or when it carries a valid personal access token in an
// "Authorization: Bearer" header. Other requests get what auth.Authenticate
// gives a guest: a 401 for JSON requests.
//
// After it, r.User, auth.User and the policies return the token's user, and
// [CurrentToken] returns the token.
func Auth[U auth.Authenticatable]() web.Middleware {
	return authenticate[U]{}
}

type authenticate[U auth.Authenticatable] struct{}

func (authenticate[U]) Handle(r *web.Request, next web.Next) *web.Response {
	// The session already knows the user: a first-party SPA needs no token.
	if auth.ID(r) != "" {
		return next(r)
	}

	user, token, err := userFromToken[U](r)
	if err != nil {
		return web.Fail(err)
	}
	if token != nil {
		r = r.WithContext(context.WithValue(r.Context(), tokenKey{}, token))
	}

	// auth.Via installs the user for the request, answers a guest with a
	// 401, and honors the test client's ActingAs.
	return auth.Via(func(*web.Request) (*U, error) { return user, nil }).Handle(r, next)
}

type tokenKey struct{}

// CurrentToken returns the personal access token that authenticated the
// request in ctx, or nil when no token did, such as for a session user.
func CurrentToken(ctx context.Context) *PersonalAccessToken {
	token, _ := ctx.Value(tokenKey{}).(*PersonalAccessToken)

	return token
}

// userFromToken returns the user and the token that the request's bearer
// token names, or nils when it names no valid token.
func userFromToken[U auth.Authenticatable](r *web.Request) (*U, *PersonalAccessToken, error) {
	plain := r.BearerToken()
	if plain == "" {
		return nil, nil, nil
	}

	token, err := FindToken(r, plain)
	if err != nil || token == nil {
		return nil, nil, err
	}

	s := from[U](r)
	now := date.Now(r)
	if !s.valid(token, now) || token.TokenableType != s.cfg.TokenableType {
		return nil, nil, nil
	}

	user, err := s.users.Find(r, strconv.FormatInt(token.TokenableID, 10))
	if err != nil || user == nil {
		return nil, nil, err
	}

	if err := touch(r, token, now); err != nil {
		return nil, nil, err
	}

	return user, token, nil
}

// valid reports whether token still works at now: neither its own
// expiration date nor the configured lifetime has passed.
func (s *Sanctum[U]) valid(token *PersonalAccessToken, now time.Time) bool {
	if token.Expired(now) {
		return false
	}

	return s.cfg.Expiration <= 0 || now.Before(token.CreatedAt.Add(s.cfg.Expiration))
}

// lastUsedPrecision is how stale last_used_at may get. Writing it at most
// once a minute spares the database a write on every API request.
const lastUsedPrecision = time.Minute

// touch records that token was used at now.
func touch(ctx context.Context, token *PersonalAccessToken, now time.Time) error {
	if token.LastUsedAt != nil && now.Sub(*token.LastUsedAt) < lastUsedPrecision {
		return nil
	}

	return model.Update(ctx, token, db.Values{"last_used_at": now})
}
