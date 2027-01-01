package app

import "github.com/Joskmo/expense-splitter-bot/internal/access"

type adminMessages struct {
	panel, invite, personal, users, links, add                    string
	askGrant, askPersonal, badID, adminFixed, confirm             string
	confirmGrant, confirmPersonal, confirmBlock, confirmRestore   string
	noUsers, organizer, guest, requested, blocked, block, restore string
	full, noAccess, approve, confirmApprove, approved             string
	guestLink, blockedGuestLink, pendingGuestLink                 string
	noLinks, anyUser, expires, issued, revoke, confirmRevoke      string
	linkGone, revoked                                             string
}

func (r request) adminMessages() *adminMessages {
	if r.m == &ru {
		return &adminRU
	}
	return &adminEN
}

func (m *adminMessages) status(user access.User) string {
	role := m.organizer
	if user.Guest {
		role = m.guest
	}
	if user.Blocked {
		return role + " · " + m.blocked
	}
	if pendingHostRequest(user) {
		return role + " · " + m.requested
	}
	return role
}

var adminEN = adminMessages{
	panel:            "Access administration\nAdministrator Telegram ID: %d (read-only)\nActive accounts: %d/%d\nPending host requests: %d",
	invite:           "Invite",
	personal:         "Personal link",
	users:            "Users",
	links:            "Links",
	add:              "Add by ID",
	askGrant:         "Send the Telegram ID to grant access to.",
	askPersonal:      "Send the Telegram ID that may use this link.",
	badID:            "Enter a valid Telegram ID in decimal digits, without leading zeros.",
	adminFixed:       "The administrator already has access and cannot be managed here.",
	confirm:          "Confirm",
	confirmGrant:     "Grant access to Telegram ID %d?",
	confirmPersonal:  "Create a one-use link that grants the organizer role to Telegram ID %d?",
	confirmBlock:     "Block Telegram ID %d and discard their current draft?",
	confirmRestore:   "Restore access for Telegram ID %d?",
	noUsers:          "No managed users.",
	organizer:        "Organizer",
	guest:            "Guest",
	requested:        "Host request pending",
	blocked:          "Blocked",
	block:            "Block",
	restore:          "Restore",
	full:             "All %d access slots are in use. Block an account to free a slot, then try again.",
	noAccess:         "No active access",
	approve:          "Approve",
	confirmApprove:   "Approve the host request from Telegram ID %d and grant organizer access?",
	approved:         "Host request approved for Telegram ID %d.",
	guestLink:        "This account already has guest access. Send them an admin access link to grant organizer access.",
	blockedGuestLink: "This guest is blocked. Restore their access in Users before sending an admin access link.",
	pendingGuestLink: "This guest has a pending host request. Open their details in Users to approve it, or send them an admin access link.",
	noLinks:          "No active links.",
	anyUser:          "Any new user or existing guest",
	expires:          "expires",
	issued:           "This link grants full organizer access. It can be used once within 7 days and is shown only once. Share it privately.",
	revoke:           "Revoke",
	confirmRevoke:    "Revoke this link?",
	linkGone:         "This link is no longer active.",
	revoked:          "Link #%d revoked.",
}

var adminRU = adminMessages{
	panel:            "Управление доступом\nTelegram ID администратора: %d (нельзя изменить)\nАктивные аккаунты: %d/%d\nЗапросы на роль организатора: %d",
	invite:           "Пригласить",
	personal:         "Персональная ссылка",
	users:            "Пользователи",
	links:            "Ссылки",
	add:              "Добавить по ID",
	askGrant:         "Отправьте Telegram ID пользователя, которому нужно выдать доступ.",
	askPersonal:      "Отправьте Telegram ID того, кто сможет открыть ссылку.",
	badID:            "Введите корректный Telegram ID цифрами, без ведущих нулей.",
	adminFixed:       "У администратора уже есть доступ. Его нельзя изменить здесь.",
	confirm:          "Подтвердить",
	confirmGrant:     "Выдать доступ пользователю с Telegram ID %d?",
	confirmPersonal:  "Создать одноразовую ссылку, которая даст роль организатора пользователю с Telegram ID %d?",
	confirmBlock:     "Заблокировать Telegram ID %d и удалить текущий черновик пользователя?",
	confirmRestore:   "Восстановить доступ для Telegram ID %d?",
	noUsers:          "Нет пользователей для управления.",
	organizer:        "Организатор",
	guest:            "Гость",
	requested:        "Запрос на роль организатора",
	blocked:          "Заблокирован",
	block:            "Заблокировать",
	restore:          "Восстановить",
	full:             "Все %d мест заняты. Заблокируйте один аккаунт, чтобы освободить место, и повторите попытку.",
	noAccess:         "Нет активного доступа",
	approve:          "Одобрить",
	confirmApprove:   "Одобрить запрос пользователя с Telegram ID %d и дать ему доступ организатора?",
	approved:         "Запрос пользователя с Telegram ID %d одобрен.",
	guestLink:        "У этого пользователя уже есть гостевой доступ. Чтобы дать ему доступ организатора, отправьте ссылку доступа из панели администратора.",
	blockedGuestLink: "Этот гость заблокирован. Восстановите доступ в разделе «Пользователи», прежде чем отправить ссылку доступа из панели администратора.",
	pendingGuestLink: "Этот гость запросил доступ организатора. Одобрите запрос в карточке пользователя или отправьте ссылку доступа из панели администратора.",
	noLinks:          "Нет действующих ссылок.",
	anyUser:          "Любой новый пользователь или действующий гость",
	expires:          "действует до",
	issued:           "Ссылка даёт полный доступ организатора. Её можно использовать один раз в течение 7 дней, и она показывается только один раз. Отправляйте её только в личных сообщениях.",
	revoke:           "Отозвать",
	confirmRevoke:    "Отозвать эту ссылку?",
	linkGone:         "Эта ссылка больше не действует.",
	revoked:          "Ссылка №%d отозвана.",
}
