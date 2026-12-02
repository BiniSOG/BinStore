// Package app wires the common infrastructure (Postgres, Redis, NATS) for a
// service so each main.go only contains service specific code.
package app

import (
	"context"
	"io/fs"
	"net/http"

	"github.com/binisog/binstore/backend/pkg/auth"
	"github.com/binisog/binstore/backend/pkg/cache"
	"github.com/binisog/binstore/backend/pkg/config"
	"github.com/binisog/binstore/backend/pkg/database"
	"github.com/binisog/binstore/backend/pkg/events"
	"github.com/binisog/binstore/backend/pkg/server"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// Options selects which dependencies to initialise.
type Options struct {
	Migrations fs.FS // embedded FS containing a "migrations" directory; nil = no DB
	Redis      bool
	Bus        bool
}

// App holds shared dependencies.
type App struct {
	Ctx    context.Context
	Cancel context.CancelFunc
	Cfg    config.Common
	DB     *pgxpool.Pool
	Redis  *redis.Client
	Bus    *events.Bus
}

// New initialises dependencies or exits the process on failure.
func New(service string, o Options) *App {
	ctx, cancel := server.Context()
	a := &App{Ctx: ctx, Cancel: cancel, Cfg: config.Load(service)}
	var err error
	if o.Migrations != nil {
		if a.DB, err = database.Connect(ctx, a.Cfg.DatabaseURL); err != nil {
			server.Fatal("database", err)
		}
		if err = database.Migrate(ctx, a.DB, o.Migrations, "migrations"); err != nil {
			server.Fatal("migrate", err)
		}
	}
	if o.Redis {
		if a.Redis, err = cache.Connect(ctx, a.Cfg.RedisURL); err != nil {
			server.Fatal("redis", err)
		}
	}
	if o.Bus {
		if a.Bus, err = events.Connect(ctx, a.Cfg.NatsURL, service); err != nil {
			server.Fatal("nats", err)
		}
	}
	return a
}

// Serve runs the HTTP server with JWT parsing enabled, then releases resources.
func (a *App) Serve(mux *http.ServeMux) {
	err := server.Run(a.Ctx, a.Cfg.Service, a.Cfg.Port, mux, auth.Middleware(a.Cfg.JWTSecret))
	if a.Bus != nil {
		a.Bus.Close()
	}
	if a.DB != nil {
		a.DB.Close()
	}
	if a.Redis != nil {
		_ = a.Redis.Close()
	}
	if err != nil {
		server.Fatal("server", err)
	}
}

// Must aborts on error during startup.
func Must(err error, what string) {
	if err != nil {
		server.Fatal(what, err)
	}
}
