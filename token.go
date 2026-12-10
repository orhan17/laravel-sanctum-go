package sanctum

import (
	"context"
	"fmt"
	"go.laravel.com/auth"
	"math"
	"reflect"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// PersonalAccessToken is a row of the personal_access_tokens table: one API
// token that a user issued, with the abilities it grants.
//
// The row stores the SHA-256 hash of the token's secret, never the secret
// itself, so a leaked database doesn't leak working tokens.
type PersonalAccessToken struct {
	ID            int64  `json:"id"`
	TokenableType string `json:"-"`
	TokenableID   int64  `json:"-"`
	Name          string `json:"name"`
	Token         string `json:"-"`
	// Abilities is the JSON list that Laravel Sanctum stores in a text column.
	// A nil value grants nothing.
	Abilities  *db.JSON[[]string] `json:"abilities"`
	LastUsedAt *time.Time         `json:"last_used_at"`
	ExpiresAt  *time.Time         `json:"expires_at"`
	CreatedAt  time.Time          `json:"created_at"`
	UpdatedAt  time.Time          `json:"updated_at"`
}

// AllAbilities is the ability that grants every other ability.
const AllAbilities = "*"

// AbilityList returns the abilities the token grants.
func (t *PersonalAccessToken) AbilityList() []string {
	if t.Abilities == nil {
		return nil
	}

	return t.Abilities.V
}

// Can reports whether the token grants ability, either by name or through
// [AllAbilities].
func (t *PersonalAccessToken) Can(ability string) bool {
	abilities := t.AbilityList()

	return slices.Contains(abilities, AllAbilities) || slices.Contains(abilities, ability)
}

// Cant reports whether the token doesn't grant ability.
func (t *PersonalAccessToken) Cant(ability string) bool {
	return !t.Can(ability)
}

// Expired reports whether the token's expiration date has passed at now. A
// token without an expiration date never expires on its own.
func (t *PersonalAccessToken) Expired(now time.Time) bool {
	return t.ExpiresAt != nil && !now.Before(*t.ExpiresAt)
}

// Tokens returns the tokens user has issued, newest first.
func Tokens[U auth.Authenticatable](ctx context.Context, user *U) ([]PersonalAccessToken, error) {
	id, err := tokenableID(user)
	if err != nil {
		return nil, err
	}

	return model.Query[PersonalAccessToken]().
		WhereEq("tokenable_type", from[U](ctx).cfg.TokenableType).
		WhereEq("tokenable_id", id).
		OrderByDesc("id").
		Get(ctx)
}

// tokenableID returns the integer primary key of user, which the token rows
// store in tokenable_id.
func tokenableID[U auth.Authenticatable](user *U) (int64, error) {
	if user == nil {
		return 0, fmt.Errorf("sanctum: the %s is nil", reflect.TypeFor[U]())
	}

	field, err := model.KeyField(reflect.TypeFor[U]())
	if err != nil {
		return 0, fmt.Errorf("sanctum: %w", err)
	}

	key := reflect.ValueOf(user).Elem().FieldByIndex(field.Index)
	switch {
	case key.CanInt():
		return key.Int(), nil
	case key.CanUint() && key.Uint() <= math.MaxInt64:
		return int64(key.Uint()), nil
	case key.CanUint():
		return 0, fmt.Errorf("sanctum: the %s key %d doesn't fit the tokenable_id column", reflect.TypeFor[U](), key.Uint())
	}

	return 0, fmt.Errorf("sanctum: the %s key is a %s, but tokens refer to users by an integer key", reflect.TypeFor[U](), key.Type())
}
