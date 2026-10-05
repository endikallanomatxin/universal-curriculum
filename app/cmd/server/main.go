package main

import (
	"log"
)

func main() {
	app, err := setup()
	if err != nil {
		log.Fatalf("Set up server: %v", err)
	}
	if err := app.Run(); err != nil {
		log.Fatalf("Run server: %v", err)
	}
}
