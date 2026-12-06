package main

import (
	"embed"
	"log"

	"github.com/ha-li/codeograph/internal/app"
)

// assets is the built frontend, embedded into the binary. go:embed only reaches
// files in this package's folder or below, so it lives here and is passed to
// the app.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if err := app.New(assets).Run(); err != nil {
		log.Fatal(err)
	}
}
