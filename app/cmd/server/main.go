package main

import (
	"context"
	"log"
)

func main() {
	app, err := setup()
	if err != nil {
		log.Fatalf("Set up server: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if app.Config.Embedder != nil {
		go indexEmbeddings(ctx, app.Database, app.Config.Embedder)
	}
	if err := app.Run(); err != nil {
		log.Fatalf("Run server: %v", err)
	}
}
