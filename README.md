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

## Issuing tokens

```go
issued, err := sanctum.CreateToken(ctx, &user, "iPhone",
	sanctum.WithAbilities("posts:read", "posts:write"),
	sanctum.ExpiresAt(time.Now().AddDate(0, 0, 30)),
)

// Show this once: the database keeps only its SHA-256 hash.
issued.PlainTextToken // "1|Zx8kQ2mN7vB4tR9wL1pS6dF3gH5jK0cV2bN8mQ4w90225ff2"
```

Without `WithAbilities`, a token grants every ability (`*`), as in Laravel Sanctum. List a user's tokens with `sanctum.Tokens(ctx, &user)`, and look one up from its plain-text value with `sanctum.FindToken(ctx, plainText)`.

### Token prefix

Set `SANCTUM_TOKEN_PREFIX` (for example `acme_`) to start every new secret with a prefix, so secret scanners such as GitHub's can recognize leaked tokens. Every secret also ends with the CRC32 checksum of its random part.

### Compatible with Laravel Sanctum

The `personal_access_tokens` migration has the same name and schema as Laravel Sanctum's, and tokens use the same `{id}|{secret}` format and SHA-256 hash. A Go application that shares its database with a PHP application accepts the tokens the PHP application issued, and the other way round.

## Coming next

```go
// Protect routes: a session (SPA) or a bearer token (API clients).
route.Middleware(sanctum.Auth[models.User](), sanctum.Abilities("posts:read")).Group(...)

// Check abilities inside a handler.
if sanctum.TokenCan(r, "posts:write") { ... }
```

- Request guard for bearer tokens, alongside the session
- Ability middleware, expiration and `last_used_at`
- `sanctum:prune-expired` command for the scheduler

## License

MIT. See [LICENSE.md](LICENSE.md).
