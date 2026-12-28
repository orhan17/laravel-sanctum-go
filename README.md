# Laravel Sanctum for Laravel Go

A community port of [Laravel Sanctum](https://github.com/laravel/sanctum) to [Laravel Go](https://laravel.com/go): personal access tokens in Laravel Sanctum's own table and format, so a Go and a PHP application can accept the same tokens.

> **Status:** early release (`v0.x`). The API may change before `v1.0.0`; breaking changes will be listed in the release notes.

## Do you need this package?

Since v0.6.0, Laravel Go has [personal access tokens](https://laravel.com/go/docs/api-authentication) of its own, with scopes, expiration, pruning and session authentication for SPAs. **For a new application, start with those.** This package is for what they don't cover:

- **Tokens shared with PHP.** Your application uses the `personal_access_tokens` table of a Laravel application, or replaces one whose clients must keep their tokens.
- **Several user models.** Users and admins, for example, each have tokens. The built-in ones belong to one model.
- **One lifetime for all tokens.** `SANCTUM_EXPIRATION` also ends tokens that were issued without a date.

| | Built-in | This package |
| --- | --- | --- |
| Laravel Go | v0.6.0 or later | v0.5.0 or later |
| Tokens issued by Laravel Sanctum | Not accepted | Accepted |
| Models with tokens | One | Several |
| User IDs | Integers, or UUIDs with your own migration | Integers |
| Limits on a token | Scopes, `auth.RequireScopes` | Abilities, `sanctum.Abilities` |
| Lifetime | Per token | Per token, and for all tokens |

Use one or the other, not both: each has a table named `personal_access_tokens`, with different columns. Tokens can't move between them either, so after a switch, clients need new ones.

## Installation

```shell
go get github.com/orhan17/laravel-sanctum-go
```

The package needs Laravel Go v0.5.0 or later. Your user model implements `auth.Authenticatable` (`AuthIdentifier`, `AuthPassword` and `AuthRememberToken`), as Laravel Go asks of every user model; see its [upgrade guide](https://github.com/laravel/go-framework/blob/0.x/docs/upgrade.md).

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

The `personal_access_tokens` migration has the same name and schema as Laravel Sanctum's, and tokens use the same `{id}|{secret}` format and SHA-256 hash.

A token row also names its model in `tokenable_type`. Laravel Go names a `User` model `user`, while a PHP application without a morph map stores its class, `App\Models\User`. To share the tokens table with a PHP application, set the PHP class:

```go
sanctum.New[models.User](func(cfg *sanctum.Config) {
	cfg.TokenableType = `App\Models\User`
})
```

A `MorphName` method on the model does the same for the whole application:

```go
func (User) MorphName() string { return `App\Models\User` }
```

Or keep `user` and map it on the PHP side with `Relation::enforceMorphMap(['user' => User::class])`. Either way, the Go application then accepts the tokens the PHP application issued, and the other way round.

## Protecting routes

`sanctum.Auth` accepts a bearer token (mobile apps and API clients) or a user logged in with the session (your SPA). API routes in Laravel Go have no session by default, so on them the session works only with [`StatefulAPI`](#spa-authentication):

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

- `AnyAbility()` with no abilities lets no request through, so a route whose list comes out empty isn't left open.

### SPA authentication

A first-party SPA logs in through a web route with the session, then calls the API with its session cookie, as with Laravel's `statefulApi()`. Turn it on with `StatefulAPI`:

```go
Packages: []laravel.Package{sanctum.New[models.User]().StatefulAPI()},
```

A request to an API route whose `Referer` or `Origin` is one of the stateful domains then runs through the web middleware group first: it gets the session, the CSRF check and the session user, so `sanctum.Auth` lets the user in without a token. Every other request, such as a mobile app's, stays stateless and needs a token.

- The web group needs `auth.Session[models.User]{}`, as your web routes do.
- `SANCTUM_STATEFUL_DOMAINS` lists the SPA's hosts with their ports, such as `app.example.com,*.example.com`. It defaults to `localhost`, `localhost:3000`, `127.0.0.1`, `127.0.0.1:8000`, `::1` and the host of `APP_URL`.
- Writes from the SPA need the CSRF token. The SPA calls `GET /sanctum/csrf-cookie` before logging in to get the `XSRF-TOKEN` cookie, and Axios sends it back in the `X-XSRF-TOKEN` header.

### Several user models

`sanctum.New` installs the package for one model. For another one, such as an admin, add `sanctum.Tokenable`, which shares the tokens table and the prune command:

```go
Packages: []laravel.Package{sanctum.New[models.User](), sanctum.Tokenable[models.Admin]()},
```

Protect the admin routes with `sanctum.Auth[models.Admin]()`. A token of one model never authenticates the other, even for the same ID.

### Which users a token may load

By default the guard loads the user with `auth.ModelUsers`. If your application registers its own `auth.Users` type (for example `models.Users`, which excludes suspended accounts), pass it so suspended users lose API access too. Laravel Go doesn't let a package look up the registered type, so the package can't pick it up on its own:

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

- **User keys:** the user model needs an integer primary key, signed or unsigned. UUID and ULID keys are not supported yet.
- **Stateful API:** turned on with `StatefulAPI()` instead of `statefulApi()` in `bootstrap/app.php`. It runs the application's whole web middleware group, rather than the list in `sanctum.middleware`.
- **Several models:** each model other than the first one is installed with `sanctum.Tokenable`, since Go needs the model's type for the guard.
- **`last_used_at`:** written at most once a minute, see [Expiration](#expiration).

## Contributing

Contributions are welcome, from bug reports to the features of the Laravel package that aren't ported yet. If you use the package and miss something, open an issue or send a pull request. [CONTRIBUTING.md](CONTRIBUTING.md) explains how to run the checks.

## License

MIT. See [LICENSE.md](LICENSE.md).
