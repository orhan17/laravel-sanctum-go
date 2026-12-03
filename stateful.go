package sanctum

import (
	"cmp"
	"net/url"
	"path"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// defaultStatefulDomains are the domains a first-party SPA runs on in
// development, as in Laravel Sanctum's config. The host of APP_URL joins
// them.
var defaultStatefulDomains = []string{"localhost", "localhost:3000", "127.0.0.1", "127.0.0.1:8000", "::1"}

// StatefulAPI makes the API routes accept the session of a first-party SPA,
// as Laravel's statefulApi() does. A request whose Referer or Origin is one
// of [Config.StatefulDomains] runs through the web middleware group before
// the API route: it gets the session, the CSRF check and the session user,
// so [Auth] lets the logged-in user in without a token. Other requests, such
// as a mobile app's, stay stateless and need a token.
//
// It also adds the GET /sanctum/csrf-cookie route, which an SPA calls before
// logging in to get the XSRF-TOKEN cookie.
func (s *Sanctum[U]) StatefulAPI() *Sanctum[U] {
	s.stateful = true

	return s
}

// statefulDomains returns the domains of SANCTUM_STATEFUL_DOMAINS, or else
// the defaults and the host of appURL.
func statefulDomains(env *config.Env, appURL string) []string {
	if domains := env.List("SANCTUM_STATEFUL_DOMAINS"); len(domains) > 0 {
		return domains
	}

	domains := append([]string{}, defaultStatefulDomains...)
	if u, err := url.Parse(appURL); err == nil && u.Host != "" {
		domains = append(domains, u.Host)
	}

	return domains
}

// registerStateful puts the stateful middleware first in the API group and
// adds the CSRF cookie route.
func (s *Sanctum[U]) registerStateful(app *laravel.Registrar) {
	app.Middleware(func(m *laravel.Middleware) {
		m.API.Prepend(&stateful{middleware: m, domains: s.cfg.StatefulDomains})
	})
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Get("/sanctum/csrf-cookie", func(*web.Request) *web.Response {
			return web.NoContent()
		}).Name("sanctum.csrf-cookie")
	})
}

// stateful runs the web middleware group on API requests from a stateful
// domain.
type stateful struct {
	// middleware is the application's middleware. The web group is read on
	// each request, so it holds the changes the application made after the
	// package registered, such as appending auth.Session.
	middleware *laravel.Middleware
	domains    []string
}

func (m *stateful) Handle(r *web.Request, next web.Next) *web.Response {
	if !m.fromFrontend(r) {
		return next(r)
	}

	// Wrap next in the web group from the inside out, so its first
	// middleware runs first, as on a web route.
	handler := next
	group := m.middleware.Web
	for i := len(group) - 1; i >= 0; i-- {
		inner, outer := handler, group[i]
		handler = func(r *web.Request) *web.Response { return outer.Handle(r, inner) }
	}

	return handler(r)
}

// fromFrontend reports whether the request came from a page on one of the
// stateful domains, by its Referer or else its Origin, as Laravel Sanctum
// tells.
func (m *stateful) fromFrontend(r *web.Request) bool {
	source, err := url.Parse(cmp.Or(r.Header.Get("Referer"), r.Header.Get("Origin")))
	if err != nil || source.Host == "" {
		return false
	}
	host := strings.ToLower(source.Host)
	for _, domain := range m.domains {
		if ok, _ := path.Match(strings.ToLower(domain), host); ok {
			return true
		}
	}

	return false
}
