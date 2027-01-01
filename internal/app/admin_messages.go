package app

type adminMessages struct {
	panel, invite, personal, users, links, add                  string
	askGrant, askPersonal, badID, adminFixed, confirm           string
	confirmGrant, confirmPersonal, confirmBlock, confirmRestore string
	noUsers, active, blocked, block, restore                    string
	noLinks, anyUser, expires, issued, revoke, confirmRevoke    string
	linkGone, revoked                                           string
}

func (r request) adminMessages() *adminMessages {
	if r.m == &ru {
		return &adminRU
	}
	return &adminEN
}

func (m *adminMessages) status(blocked bool) string {
	if blocked {
		return m.blocked
	}
	return m.active
}

var adminEN = adminMessages{
	panel:           "Access administration\nAdministrator Telegram ID: %d (read-only)",
	invite:          "Invite",
	personal:        "Personal link",
	users:           "Users",
	links:           "Links",
	add:             "Add by ID",
	askGrant:        "Send the Telegram ID to grant access to.",
	askPersonal:     "Send the Telegram ID that may use this link.",
	badID:           "Enter a valid Telegram ID in decimal digits, without leading zeros.",
	adminFixed:      "The administrator already has access and cannot be managed here.",
	confirm:         "Confirm",
	confirmGrant:    "Grant access to Telegram ID %d?",
	confirmPersonal: "Create a one-use link for Telegram ID %d?",
	confirmBlock:    "Block Telegram ID %d and discard their current draft?",
	confirmRestore:  "Restore access for Telegram ID %d?",
	noUsers:         "No managed users.",
	active:          "Active",
	blocked:         "Blocked",
	block:           "Block",
	restore:         "Restore",
	noLinks:         "No active links.",
	anyUser:         "Any new user",
	expires:         "expires",
	issued:          "One-use invite. Valid for 7 days; the link is shown only once.",
	revoke:          "Revoke",
	confirmRevoke:   "Revoke this link?",
	linkGone:        "This link is no longer active.",
	revoked:         "Link #%d revoked.",
}

var adminRU = adminMessages{
	panel:           "Управление доступом\nTelegram ID администратора: %d (нельзя изменить)",
	invite:          "Пригласить",
	personal:        "Персональная ссылка",
	users:           "Пользователи",
	links:           "Ссылки",
	add:             "Добавить по ID",
	askGrant:        "Отправьте Telegram ID пользователя, которому нужно выдать доступ.",
	askPersonal:     "Отправьте Telegram ID того, кто сможет открыть ссылку.",
	badID:           "Введите корректный Telegram ID цифрами, без ведущих нулей.",
	adminFixed:      "У администратора уже есть доступ. Его нельзя изменить здесь.",
	confirm:         "Подтвердить",
	confirmGrant:    "Выдать доступ пользователю с Telegram ID %d?",
	confirmPersonal: "Создать одноразовую ссылку для Telegram ID %d?",
	confirmBlock:    "Заблокировать Telegram ID %d и удалить текущий черновик пользователя?",
	confirmRestore:  "Восстановить доступ для Telegram ID %d?",
	noUsers:         "Нет пользователей для управления.",
	active:          "Доступ открыт",
	blocked:         "Заблокирован",
	block:           "Заблокировать",
	restore:         "Восстановить",
	noLinks:         "Нет действующих ссылок.",
	anyUser:         "Любой новый пользователь",
	expires:         "действует до",
	issued:          "Одноразовое приглашение. Действует 7 дней; ссылка показывается только один раз.",
	revoke:          "Отозвать",
	confirmRevoke:   "Отозвать эту ссылку?",
	linkGone:        "Эта ссылка больше не действует.",
	revoked:         "Ссылка №%d отозвана.",
}
