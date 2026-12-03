# Laravel Sanctum for Laravel Go

A community port of [Laravel Sanctum](https://github.com/laravel/sanctum) to [Laravel Go](https://laravel.com/go): personal access tokens with abilities for mobile apps and API clients, alongside the session authentication Laravel Go already gives SPAs.

> **Status:** early release (`v0.x`). The API may change before `v1.0.0`; breaking changes will be listed in the release notes.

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

## Protecting routes

`sanctum.Auth` accepts either a logged-in session (your SPA) or a bearer token (mobile apps and API clients):

```go
API: func(route *routing.Router, _ *config.Config) {
	route.Middleware(sanctum.Auth[models.User]()).Group(func(route *routing.Router) {
		route.Get("/user", showUser)
		route.Middleware(sanctum.Abilities("posts:read", "posts:write")).Post("/posts", storePost)
		route.Middleware(sanctum.AnyAbility("posts:read", "posts:admin")).Get("/posts", listPosts)
	})
},
```

A request without a valid token or session gets `401`. In a handler, `r.User[models.User]()` returns the user as usual.

- `Abilities` requires every listed ability, `AnyAbility` at least one. A missing ability returns `403 Invalid ability provided.`
- `sanctum.TokenCan(r, "posts:write")` checks an ability inside a handler.
- `sanctum.CurrentToken(r)` returns the token of the request, or `nil` for a session.

As in Laravel Sanctum, a user who logged in through the session has every ability: abilities limit what a token can do, not what a user can do. Keep checking permissions with your policies.

### Which users a token may load

By default the guard loads the user with `auth.ModelUsers`. If your application registers its own `auth.Users` type (for example `models.Users`, which excludes suspended accounts), pass it so suspended users lose API access too:

```go
sanctum.New[models.User]().WithUsers(models.Users{})
```

## Expiration

A token stops working at its own `ExpiresAt` date. To limit every token's lifetime, set `SANCTUM_EXPIRATION` in minutes:

```env
SANCTUM_EXPIRATION=525600
```

The guard updates a token's `last_used_at` at most once a minute, so a busy client doesn't write to the database on every request. Laravel Sanctum writes it on every request.

### Pruning expired tokens

Expired tokens stay in the table until you delete them. Schedule the `sanctum:prune-expired` command, which deletes tokens expired for more than the given number of hours (24 by default):

```go
s.Command("sanctum:prune-expired --hours=24").Daily()
```

## Testing

Issue a real token in the test and send it with `WithToken`:

```go
issued, err := sanctum.CreateToken(client.Context(), &user, "test", sanctum.WithAbilities("posts:read"))
if err != nil {
	t.Fatal(err)
}

client.WithToken(issued.PlainTextToken).GetJSON("/api/posts").AssertOK()
client.WithToken(issued.PlainTextToken).PostJSON("/api/posts", post).AssertForbidden()
```

For routes that don't care about abilities, `client.ActingAs(&user)` logs the user in through the session, which `sanctum.Auth` accepts.

## Differences from Laravel Sanctum

- **User keys:** the user model needs an integer primary key. UUID and ULID keys are not supported yet.
- **Stateful domains:** Laravel Sanctum lets an SPA call API routes with its session cookie. Laravel Go already authenticates SPAs with the session on web routes, so this package doesn't port `SANCTUM_STATEFUL_DOMAINS`.
- **`last_used_at`:** written at most once a minute, see [Expiration](#expiration).

## Contributing

Contributions are welcome, from bug reports to the features of the Laravel package that aren't ported yet. If you use the package and miss something, open an issue or send a pull request. [CONTRIBUTING.md](CONTRIBUTING.md) explains how to run the checks.

## License

MIT. See [LICENSE.md](LICENSE.md).
