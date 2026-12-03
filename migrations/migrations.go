// Package migrations holds the database migrations that Sanctum adds to an
// application.
package migrations

import "go.laravel.com/db"

// All are Sanctum's migrations. The package registers them, so applications
// don't list them themselves.
//
// The migration keeps the name and the schema of Laravel Sanctum's PHP
// migration, so a database that a PHP application already migrated with
// Sanctum doesn't run it twice, and tokens issued by either application work
// in both.
var All = []db.Migration{
	{Name: "2019_12_14_000001_create_personal_access_tokens_table", Run: createPersonalAccessTokensTable},
}
