// Package bootstrap constructs Warden Web UI's runtime dependencies and HTTP configuration.
package bootstrap

import (
	"context"
	"errors"
	"fmt"

	"github.com/gi8lino/keycloak-warden/pkg/client"
	"github.com/gi8lino/warden-webui/internal/cli"
	"github.com/gi8lino/warden-webui/internal/sqlite"
)

// Infrastructure owns persistence and the server-side Warden API client.
type Infrastructure struct {
	// store persists accounts and sessions.
	store *sqlite.Store
	// warden authenticates administrative requests to the upstream Warden API.
	warden *client.Client
}

// NewInfrastructure opens the private store and prepares the upstream client.
func NewInfrastructure(ctx context.Context, cfg cli.Flags) (*Infrastructure, error) {
	store, err := sqlite.Open(ctx, cfg.Database)
	if err != nil {
		return nil, fmt.Errorf("open Web UI database: %w", err)
	}

	options := []client.Option{
		client.WithRequestTimeout(cfg.WardenRequestTimeout),
		client.WithMaintenanceTimeout(cfg.WardenMaintenanceTimeout),
		client.WithMaxResponseBytes(cfg.WardenMaxResponseBytes),
	}
	if cfg.AllowInsecureWardenHTTP {
		options = append(options, client.WithAllowInsecureHTTP())
	}

	warden, err := client.New(cfg.WardenURL, cfg.WardenToken.Reveal(), options...)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("configure Warden API client: %w", err), store.Close())
	}

	return &Infrastructure{
		store:  store,
		warden: warden,
	}, nil
}

// Close releases the private store after HTTP listeners have stopped.
func (i *Infrastructure) Close() error { return i.store.Close() }
