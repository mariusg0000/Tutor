// Package app wires the validated configuration into a running server: it
// connects persistence, loads the embedded lesson catalog, initializes the
// asset store and optional provider,
// assembles the application state, and serves the route surface with graceful
// shutdown on SIGINT/SIGTERM.
package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"tutor-server/internal/ai/catalog"
	ai "tutor-server/internal/ai/providers"
	"tutor-server/internal/assets"
	"tutor-server/internal/config"
	"tutor-server/internal/learning"
	"tutor-server/internal/persistence"
	"tutor-server/internal/routes"
	"tutor-server/internal/state"
	"tutor-server/internal/usage"
)

// Run starts the server from a validated configuration and blocks until a
// shutdown signal is received. The database is closed before returning.
func Run(cfg *config.Config, configPath string) error {
	db, err := persistence.Connect(cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer db.Close()

	lessons, err := learning.LoadEmbeddedCatalog()
	if err != nil {
		return err
	}

	if err := assets.Initialize(cfg.AssetStoragePath); err != nil {
		return err
	}

	appState := &state.AppState{
		DB:                  db,
		Cfg:                 cfg,
		Lessons:             lessons,
		AI:                  usage.New(nil),
		AssetStorage:        &assets.AssetStorage{Root: cfg.AssetStoragePath},
		ConfigPath:          configPath,
		SessionCookieSecure: cfg.SessionCookieSecure,
	}

	catalogClient := &http.Client{
		Transport: &http.Transport{
			DialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		},
	}
	catalogService := catalog.New(catalogClient, func() ([]string, error) {
		active := appState.AI.Provider()
		chatGpt, ok := active.(*ai.ChatGptProvider)
		if !ok || chatGpt == nil {
			return nil, &ai.ProviderError{Kind: ai.ProviderUnavailable}
		}
		return chatGpt.DiscoverModels()
	})

	var provider ai.Provider
	if cfg.AI != nil {
		switch cfg.AI.Provider {
		case config.AIProviderChatGpt:
			provider, err = ai.New(cfg, configPath)
		case config.AIProviderOpenCodeGo, config.AIProviderCommandCode:
			provider, err = ai.NewOpenAICompatible(cfg.AI, catalogService)
		}
		if err != nil {
			return err
		}
	}
	appState.AI.SetProvider(provider)
	appState.Catalog = catalogService

	handler := routes.Router(appState)

	listener, err := net.Listen("tcp", cfg.BindAddress)
	if err != nil {
		return err
	}

	server := &http.Server{Handler: handler}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
