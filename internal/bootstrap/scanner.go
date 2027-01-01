package bootstrap

import (
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Joskmo/expense-splitter-bot/internal/app"
	"github.com/Joskmo/expense-splitter-bot/internal/fiscal"
	"github.com/Joskmo/expense-splitter-bot/internal/receipt"
	"github.com/Joskmo/expense-splitter-bot/internal/vision"
)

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
