package bootstrap

import (
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition/fiscal"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/recognition/vision"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
)

func configuredModel() string {
	model := strings.TrimSpace(os.Getenv("OPENAI_MODEL"))
	if model == "" {
		return "gpt-6.2-sol"
	}
	return model
}

func newReceiptScanner() bot.Scanner {
	fallback := vision.New(strings.TrimSpace(os.Getenv("CHATGPT_API_KEY")), configuredModel(),
		"https://api.openai.com/v1/chat/completions", &http.Client{Timeout: 55 * time.Second})
	var lookup receipt.Lookup
	if token := strings.TrimSpace(os.Getenv("PROVERKACHEKA_TOKEN")); token != "" {
		lookup = fiscal.New(token, "https://proverkacheka.com/api/v1/check/get", &http.Client{Timeout: 5 * time.Second})
	}
	return receipt.New(fallback, lookup)
}
