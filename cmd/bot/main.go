package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/Joskmo/expense-splitter-bot/internal/bootstrap"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := bootstrap.Run(ctx)
	stop()
	if err != nil {
		log.Fatal(err)
	}
}
