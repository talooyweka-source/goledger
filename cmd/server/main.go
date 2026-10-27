package main

import "github.com/talooyweka-source/goledger/internal/app"

// The application itself lives in internal/app; this entrypoint exists so the
// binary can be built the conventional way: go build -o goledger ./cmd/server
func main() {
	app.Run()
}
