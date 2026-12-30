package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	cfg "github.com/dwi-mahardika05/go-pawcore/config"
	srv "github.com/dwi-mahardika05/go-pawcore/server"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	c, err := cfg.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if err := srv.Run(ctx, c); err != nil {
		log.Fatalf("server: %v", err)
	}
}
