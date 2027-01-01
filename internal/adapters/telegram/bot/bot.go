package bot

import (
	"context"

	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/chat"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/client"
	"github.com/Joskmo/expense-splitter-bot/internal/adapters/telegram/miniapp"
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
	"github.com/Joskmo/expense-splitter-bot/internal/application/coordination"
)

// Bot wires the chat bot and Mini App service to the same runtime.
type Bot struct {
	runtime *coordination.Runtime
	chat    *chat.Bot
	mini    *miniapp.Service
}

func New(repo application.Repository, tg chat.Messenger, scanner application.Scanner, username string, adminID int64, acl access.Store) *Bot {
	return NewWithRuntime(repo, tg, scanner, username, adminID, acl, coordination.NewRuntime())
}

// NewWithRuntime wires both adapters to the supplied runtime.
func NewWithRuntime(repo application.Repository, tg chat.Messenger, scanner application.Scanner, username string, adminID int64, acl access.Store, rt *coordination.Runtime) *Bot {
	c := chat.New(repo, tg, scanner, username, adminID, acl, rt)
	m := miniapp.New(repo, scanner, username, adminID, acl, rt, c)
	return &Bot{runtime: rt, chat: c, mini: m}
}

func (b *Bot) Handle(ctx context.Context, u telegram.Update) error {
	return b.chat.Handle(ctx, u)
}

func (b *Bot) Mini(ctx context.Context, u miniapp.MiniUser, in miniapp.MiniInput) (miniapp.MiniOutput, error) {
	return b.mini.Mini(ctx, u, in)
}

// EnableMini configures the chat Mini App origin, or just validates it on a zero Bot.
func (b *Bot) EnableMini(raw string) error {
	if b.chat == nil {
		return chat.ValidateMiniURL(raw)
	}
	return b.chat.EnableMini(raw)
}
