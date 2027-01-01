package app_test

import (
	"context"

	"github.com/Joskmo/expense-splitter-bot/internal/access"
	"github.com/Joskmo/expense-splitter-bot/internal/app"
)

type testAccessStore struct {
	access.Store
}

func (testAccessStore) User(_ context.Context, uid int64) (access.User, bool, error) {
	return access.User{ID: uid}, true, nil
}

func newTestBot(repo app.Repository, tg app.Messenger, scanner app.Scanner, username string) *app.Bot {
	return app.New(repo, tg, scanner, username, 899999999, testAccessStore{})
}
