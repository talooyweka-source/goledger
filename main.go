package main

import (
	"log"

	"github.com/talooyweka-source/goledger/internal/app"
)

// This wrapper exists only so `go run .` from the repository root starts the
// real application. It contains no logic of its own: an earlier scaffold here
// served a demo API on :8080 without the health check or the real routes, which
// made a running server look broken. All boot behaviour lives in internal/app.
func main() {
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
