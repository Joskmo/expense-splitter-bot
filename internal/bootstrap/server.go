package bootstrap

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"time"

	botapp "github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/miniapp/http"
)

const miniListenAddr = ":8080"

var errMiniURL = errors.New("MINI_APP_URL must be a valid HTTPS origin")

func serveMini(ctx context.Context, listener net.Listener, token string, tg *telegram.Client, bot *botapp.Bot) error {
	const (
		readTimeout = 15 * time.Second
		scanWindow  = 200 * time.Second
	)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	server := &http.Server{
		Handler:           mini.New(token, bot, "/app/web"),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       readTimeout,
		WriteTimeout:      readTimeout + scanWindow,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    24 << 10,
		BaseContext:       func(net.Listener) context.Context { return ctx },
		// net/http panic logs may contain values from requests.
		ErrorLog: log.New(io.Discard, "", 0),
	}

	serveDone := make(chan error, 1)
	go func() {
		defer cancel()
		serveDone <- server.Serve(listener)
	}()
	pollDone := make(chan error, 1)
	go func() {
		defer cancel()
		pollDone <- poll(ctx, tg, bot)
	}()

	<-ctx.Done()
	shutdownCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	shutdownErr := server.Shutdown(shutdownCtx)
	if shutdownErr != nil {
		_ = server.Close()
	}
	serveErr, pollErr := <-serveDone, <-pollDone
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return errors.New("Mini App HTTP server failed")
	}
	if shutdownErr != nil {
		return errors.New("Mini App HTTP server did not shut down cleanly")
	}
	return pollErr
}
