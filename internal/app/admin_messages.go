package app

import "github.com/Joskmo/expense-splitter-bot/internal/access"

type adminMessages struct {
	panel, invite, personal, users, links, add, back              string
	askGrant, askPersonal, badID, adminFixed, confirm             string
	targetInput, choose, chooseHint, pickerPrompt                 string
	pickerFailed, pickerClosed, targetPending                     string
	targetHidden, targetOrigin, targetBot, targetInvalid          string
	targetBlocked, targetOrganizer                                string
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
	add:              "Add by ID or forward",
	back:             "Back to admin",
	askGrant:         "Who should get access?",
	askPersonal:      "Who should be able to use this link?",
	targetInput:      "Forward their message from a private chat or group, or enter their numeric Telegram ID.",
	choose:           "Choose in Telegram",
	chooseHint:       "Tap “Choose in Telegram” to select an account.",
	pickerPrompt:     "Use the keyboard below to choose a user, or forward their message or send their Telegram ID.",
	pickerFailed:     "Couldn't open the Telegram picker. Try again, forward a message, or enter the ID.",
	pickerClosed:     "Telegram picker closed.",
	targetPending:    "A user is already selected. Use Confirm above, or /cancel to start over.",
	targetHidden:     "Telegram has hidden the sender’s identity.",
	targetOrigin:     "This forward does not identify a user. Channel posts and messages sent as a chat can’t be used.",
	targetBot:        "Bots can’t be selected.",
	targetInvalid:    "This input did not identify a valid Telegram user.",
	targetBlocked:    "This account is blocked. Restore its access under Users first.",
	targetOrganizer:  "This account already has organizer access.",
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
	add:              "Добавить пользователя",
	back:             "К управлению доступом",
	askGrant:         "Кому выдать доступ?",
	askPersonal:      "Кто сможет воспользоваться ссылкой?",
	targetInput:      "Перешлите сообщение пользователя из личного чата или группы либо введите его числовой Telegram ID.",
	choose:           "Выбрать в Telegram",
	chooseHint:       "Нажмите «Выбрать в Telegram», чтобы выбрать пользователя.",
	pickerPrompt:     "Выберите пользователя кнопкой внизу, перешлите его сообщение или введите его Telegram ID.",
	pickerFailed:     "Не удалось открыть список Telegram. Попробуйте ещё раз, перешлите сообщение или введите ID.",
	pickerClosed:     "Выбор в Telegram закрыт.",
	targetPending:    "Пользователь уже выбран. Подтвердите выбор кнопкой выше или начните заново через /cancel.",
	targetHidden:     "Telegram скрыл данные отправителя.",
	targetOrigin:     "Не удалось определить отправителя. Сообщения от имени канала или чата не подходят.",
	targetBot:        "Ботов выбрать нельзя.",
	targetInvalid:    "Не удалось определить пользователя Telegram.",
	targetBlocked:    "Этот пользователь заблокирован. Сначала восстановите доступ в разделе «Пользователи».",
	targetOrganizer:  "У этого пользователя уже есть доступ организатора.",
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
