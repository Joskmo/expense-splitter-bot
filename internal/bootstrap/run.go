package bootstrap

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/sqlite"
	botapp "github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/chat"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/application/coordination"
)

// Run starts the bot and serves the Mini App when configured.
func Run(ctx context.Context) error {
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
		if err := chat.ValidateMiniURL(miniURL); err != nil {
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

	rt := coordination.NewRuntime()
	bot := botapp.NewWithRuntime(repo, tg, newReceiptScanner(), username, adminID, repo, rt)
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
