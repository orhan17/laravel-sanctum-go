package sanctum

import (
	"context"
	"flag"
	"fmt"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/model"
)

// PruneExpired is the sanctum:prune-expired command. It deletes the tokens
// that expired more than --hours ago (24 by default), both by their own
// expiration date and by SANCTUM_EXPIRATION. Schedule it in the application:
//
//	s.Command("sanctum:prune-expired --hours=24").Daily()
type PruneExpired struct {
	expiration time.Duration
	hours      int
}

func (*PruneExpired) Name() string { return "sanctum:prune-expired" }

func (*PruneExpired) Description() string {
	return "Prune tokens expired for more than the given number of hours"
}

func (p *PruneExpired) Flags(flags *flag.FlagSet) {
	flags.IntVar(&p.hours, "hours", 24, "The number of hours to retain expired tokens")
}

func (p *PruneExpired) Run(ctx context.Context, c *console.Console) error {
	if p.hours < 0 {
		return fmt.Errorf("--hours must not be negative, got %d", p.hours)
	}
	cutoff := date.Now(ctx).Add(-time.Duration(p.hours) * time.Hour)

	deleted, err := model.Query[PersonalAccessToken]().Where("expires_at", "<", cutoff).Delete(ctx)
	if err != nil {
		return fmt.Errorf("sanctum: pruning tokens past their expiration date: %w", err)
	}

	if p.expiration > 0 {
		old, err := model.Query[PersonalAccessToken]().Where("created_at", "<", cutoff.Add(-p.expiration)).Delete(ctx)
		if err != nil {
			return fmt.Errorf("sanctum: pruning tokens older than SANCTUM_EXPIRATION: %w", err)
		}
		deleted += old
	}

	noun := "tokens"
	if deleted == 1 {
		noun = "token"
	}
	c.Successf("Pruned %d %s expired for more than %d hours.", deleted, noun, p.hours)

	return nil
}
