package telegram_test

import (
	"context"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/bot"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
)

type testAccessStore struct {
	access.Store
}

func (testAccessStore) User(_ context.Context, uid int64) (access.User, bool, error) {
	return access.User{ID: uid}, true, nil
}

func newTestBot(repo bot.Repository, tg bot.Messenger, scanner bot.Scanner, username string) *bot.Bot {
	return bot.New(repo, tg, scanner, username, 899999999, testAccessStore{})
}
