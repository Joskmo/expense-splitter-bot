package main

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/app"
	"github.com/Joskmo/expense-splitter-bot/internal/fiscal"
	"github.com/Joskmo/expense-splitter-bot/internal/receipt"
	"github.com/Joskmo/expense-splitter-bot/internal/sqlite"
	"github.com/Joskmo/expense-splitter-bot/internal/telegram"
	"github.com/Joskmo/expense-splitter-bot/internal/vision"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx)
	stop()
	if err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	token := strings.TrimSpace(os.Getenv("TG_BOT_API_KEY"))
	if token == "" {
		return errors.New("TG_BOT_API_KEY is required")
	}
	adminID, err := configuredAdminID()
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return nil
	}

	miniURL := os.Getenv("MINI_APP_URL")
	var miniListener net.Listener
	if miniURL != "" {
		// Validate before getMe; the live bot needs the username from that call.
		if err := new(app.Bot).EnableMini(miniURL); err != nil {
			return errMiniURL
		}
		var config net.ListenConfig
		miniListener, err = config.Listen(ctx, "tcp", miniListenAddr)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return errors.New("Mini App HTTP server could not listen on " + miniListenAddr)
		}
		defer miniListener.Close()
	}

	path := os.Getenv("DB_PATH")
	if path == "" {
		path = "/data/events.db"
	}
	repo, err := sqlite.Open(path)
	if err != nil {
		return errors.New("could not open SQLite database; check DB_PATH and permissions")
	}
	defer func() {
		if err := repo.Close(); err != nil {
			log.Print("Could not close SQLite database")
		}
	}()

	// Telegram long polls wait 25 seconds on the server.
	tg := telegram.New(token, "https://api.telegram.org", &http.Client{Timeout: 35 * time.Second})
	username, err := tg.Username(ctx)
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		return errors.New("Telegram getMe failed; check TG_BOT_API_KEY and connectivity")
	}
	if username == "" || strings.ContainsFunc(username, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_')
	}) {
		return errors.New("Telegram getMe returned an invalid username")
	}

	bot := app.New(repo, tg, newReceiptScanner(), username, adminID, repo)
	if miniListener != nil {
		if err := bot.EnableMini(miniURL); err != nil {
			return errMiniURL
		}
	}
	log.Printf("Bot @%s started", username)
	if miniListener != nil {
		return serveMini(ctx, miniListener, token, tg, bot)
	}
	return poll(ctx, tg, bot)
}

func configuredModel() string {
	model := strings.TrimSpace(os.Getenv("OPENAI_MODEL"))
	if model == "" {
		return "gpt-6.2-sol"
	}
	return model
}

func newReceiptScanner() app.Scanner {
	fallback := vision.New(strings.TrimSpace(os.Getenv("CHATGPT_API_KEY")), configuredModel(),
		"https://api.openai.com/v1/chat/completions", &http.Client{Timeout: 55 * time.Second})
	var lookup receipt.Lookup
	if token := strings.TrimSpace(os.Getenv("PROVERKACHEKA_TOKEN")); token != "" {
		lookup = fiscal.New(token, "https://proverkacheka.com/api/v1/check/get", &http.Client{Timeout: 5 * time.Second})
	}
	return receipt.New(fallback, lookup)
}

func poll(ctx context.Context, source interface {
	Updates(context.Context, int64) ([]telegram.Update, error)
}, handler interface {
	Handle(context.Context, telegram.Update) error
}) error {
	const (
		initialBackoff = 250 * time.Millisecond
		maxBackoff     = 5 * time.Second
	)
	backoff := initialBackoff
	var offset int64
	connected := false
	for ctx.Err() == nil {
		updates, err := source.Updates(ctx, offset)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			log.Print("Telegram polling failed; retrying")
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, maxBackoff)
			continue
		}
		backoff = initialBackoff
		if !connected {
			log.Print("Telegram polling connected")
			connected = true
		}
		slices.SortFunc(updates, func(a, b telegram.Update) int { return cmp.Compare(a.ID, b.ID) })
		for _, update := range updates {
			if ctx.Err() != nil {
				return nil
			}
			if update.ID < offset {
				continue
			}
			offset = update.ID + 1
			if update.UserID <= 0 {
				continue
			}
			if err := handler.Handle(ctx, update); err != nil && ctx.Err() == nil {
				log.Printf("Telegram update %d failed", update.ID)
			}
		}
	}
	return nil
}
