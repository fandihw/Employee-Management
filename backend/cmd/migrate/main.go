package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"employee-management/backend/internal/migrate"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	os.Exit(migrate.RunCLI(ctx, os.Args[1:], os.Stdout, os.Stderr))
}
