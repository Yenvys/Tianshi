package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/Yenvys/Tianshi/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if cli.Execute(ctx) != nil {
		os.Exit(1)
	}
}
