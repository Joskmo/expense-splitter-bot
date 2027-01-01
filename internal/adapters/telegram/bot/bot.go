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

type (
	Repository = application.Repository
	Scanner    = application.Scanner
	Messenger  = chat.Messenger
)

type (
	MiniUser     = miniapp.MiniUser
	MiniInput    = miniapp.MiniInput
	MiniOutput   = miniapp.MiniOutput
	MiniAccount  = miniapp.MiniAccount
	MiniSummary  = miniapp.MiniSummary
	MiniEvent    = miniapp.MiniEvent
	MiniMember   = miniapp.MiniMember
	MiniExpense  = miniapp.MiniExpense
	MiniTransfer = miniapp.MiniTransfer
	MiniDraft    = miniapp.MiniDraft
	MiniLine     = miniapp.MiniLine
	MiniError    = miniapp.MiniError
)

// Bot wires the chat bot and Mini App service to the same runtime.
type Bot struct {
	runtime *coordination.Runtime
	chat    *chat.Bot
	mini    *miniapp.Service
}

func New(repo Repository, tg Messenger, scanner Scanner, username string, adminID int64, acl access.Store) *Bot {
	rt := coordination.NewRuntime()
	c := chat.New(repo, tg, scanner, username, adminID, acl, rt)
	m := miniapp.New(repo, scanner, username, adminID, acl, rt, c)
	return &Bot{runtime: rt, chat: c, mini: m}
}

func (b *Bot) Handle(ctx context.Context, u telegram.Update) error {
	return b.chat.Handle(ctx, u)
}

func (b *Bot) Mini(ctx context.Context, u MiniUser, in MiniInput) (MiniOutput, error) {
	return b.mini.Mini(ctx, u, in)
}

// EnableMini configures the chat Mini App origin, or just validates it on a zero Bot.
func (b *Bot) EnableMini(raw string) error {
	if b.chat == nil {
		return chat.ValidateMiniURL(raw)
	}
	return b.chat.EnableMini(raw)
}
