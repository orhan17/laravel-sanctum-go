# Laravel Sanctum for Laravel Go

A community port of [Laravel Sanctum](https://github.com/laravel/sanctum) to [Laravel Go](https://laravel.com/go): personal access tokens with abilities for mobile apps and API clients, alongside the session authentication Laravel Go already gives SPAs.

> **Status:** work in progress. The API below is the plan for `v0.1.0` and may change before the first release.

## Installation

```shell
go get github.com/orhan17/laravel-sanctum-go
```

List the package in `bootstrap/app.go`:

```go
import sanctum "github.com/orhan17/laravel-sanctum-go"

Packages: []laravel.Package{sanctum.New[models.User]()},
```

Then run `laravel migrate` to create the `personal_access_tokens` table.

## Planned API

```go
// Issue a token. The plain-text value is shown once; only its SHA-256 hash is stored.
token, err := sanctum.CreateToken(ctx, &user, "mobile", []string{"posts:read"})

// Protect routes: a session (SPA) or a bearer token (API clients).
route.Middleware(sanctum.Auth[models.User](), sanctum.Abilities("posts:read")).Group(...)

// Check abilities inside a handler.
if sanctum.TokenCan(r, "posts:write") { ... }
```

- Tokens in Sanctum's `{id}|{secret}` format, with an optional prefix for GitHub secret scanning
- Abilities, expiration and `last_used_at`
- `sanctum:prune-expired` command for the scheduler

## License

MIT. See [LICENSE.md](LICENSE.md).
