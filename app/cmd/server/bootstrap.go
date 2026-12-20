package main

import (
	"fmt"
	"universal-curriculum/internal/domain/curriculum/graph"
	"universal-curriculum/internal/infrastructure/embeddings"

	"universal-curriculum/internal/infrastructure/config"
	pgdatabase "universal-curriculum/internal/infrastructure/database"
	"universal-curriculum/internal/infrastructure/mailer"
	"universal-curriculum/internal/platform/identity"
	"universal-curriculum/internal/server"
	"universal-curriculum/internal/server/views"
)

func setup() (*server.Server, error) {
	cfg, err := config.LoadConfig()
	if err != nil {
		return nil, err
	}
	var provider graph.Embedder
	if cfg.EmbeddingEndpoint != "" || cfg.EmbeddingModel != "" {
		provider, err = embeddings.New(cfg.EmbeddingEndpoint, cfg.EmbeddingModel, cfg.EmbeddingKey, cfg.EmbeddingRevision)
		if err != nil {
			return nil, err
		}
	}
	database, err := pgdatabase.Open(cfg.PostgresConnString())
	if err != nil {
		return nil, err
	}
	templates, err := views.LoadTemplates()
	if err != nil {
		_ = database.Close()
		return nil, err
	}
	if err := identity.EnsureBootstrapAdmin(database, cfg.BootstrapAdminFullName, cfg.BootstrapAdminAlias, cfg.BootstrapAdminEmail, cfg.BootstrapAdminPassword); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("ensure bootstrap administrator: %w", err)
	}
	runtime := server.Config{
		Embedder: provider, Env: cfg.Env, Port: cfg.Port,
		AppBaseURL: cfg.AppBaseURL, TrustRenderProxyHeaders: cfg.TrustRenderProxyHeaders,
	}
	return server.New(runtime, database, templates, mailer.NewResendEmailSender(cfg.ResendAPIKey, cfg.EmailFrom)), nil
}
