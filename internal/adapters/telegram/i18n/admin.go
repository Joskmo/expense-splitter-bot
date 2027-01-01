package i18n

import (
	"github.com/Joskmo/expense-splitter-bot/internal/application"
	"github.com/Joskmo/expense-splitter-bot/internal/application/access"
)

type AdminMessages struct {
	Panel, Invite, Personal, Users, Links, Add, Back              string
	AskGrant, AskPersonal, BadID, AdminFixed, Confirm             string
	TargetInput, Choose, ChooseHint, PickerPrompt                 string
	PickerFailed, PickerClosed, TargetPending                     string
	TargetHidden, TargetOrigin, TargetBot, TargetInvalid          string
	TargetBlocked, TargetOrganizer                                string
	ConfirmGrant, ConfirmPersonal, ConfirmBlock, ConfirmRestore   string
	NoUsers, Organizer, Guest, Requested, Blocked, Block, Restore string
	Full, NoAccess, Approve, ConfirmApprove, Approved             string
	GuestLink, BlockedGuestLink, PendingGuestLink                 string
	NoLinks, AnyUser, Expires, Issued, Revoke, ConfirmRevoke      string
	LinkGone, Revoked                                             string
}

func (m *AdminMessages) Status(user access.User) string {
	role := m.Organizer
	if user.Guest {
		role = m.Guest
	}
	if user.Blocked {
		return role + " · " + m.Blocked
	}
	if application.PendingHostRequest(user) {
		return role + " · " + m.Requested
	}
	return role
}

var AdminEN = AdminMessages{
	Panel:            "Access administration\nAdministrator Telegram ID: %d (read-only)\nActive accounts: %d/%d\nPending host requests: %d",
	Invite:           "Invite",
	Personal:         "Personal link",
	Users:            "Users",
	Links:            "Links",
	Add:              "Add by ID or forward",
	Back:             "Back to admin",
	AskGrant:         "Who should get access?",
	AskPersonal:      "Who should be able to use this link?",
	TargetInput:      "Forward their message from a private chat or group, or enter their numeric Telegram ID.",
	Choose:           "Choose in Telegram",
	ChooseHint:       "Tap “Choose in Telegram” to select an account.",
	PickerPrompt:     "Use the keyboard below to choose a user, or forward their message or send their Telegram ID.",
	PickerFailed:     "Couldn't open the Telegram picker. Try again, forward a message, or enter the ID.",
	PickerClosed:     "Telegram picker closed.",
	TargetPending:    "A user is already selected. Use Confirm above, or /cancel to start over.",
	TargetHidden:     "Telegram has hidden the sender’s identity.",
	TargetOrigin:     "This forward does not identify a user. Channel posts and messages sent as a chat can’t be used.",
	TargetBot:        "Bots can’t be selected.",
	TargetInvalid:    "This input did not identify a valid Telegram user.",
	TargetBlocked:    "This account is blocked. Restore its access under Users first.",
	TargetOrganizer:  "This account already has organizer access.",
	BadID:            "Enter a valid Telegram ID in decimal digits, without leading zeros.",
	AdminFixed:       "The administrator already has access and cannot be managed here.",
	Confirm:          "Confirm",
	ConfirmGrant:     "Grant access to Telegram ID %d?",
	ConfirmPersonal:  "Create a one-use link that grants the organizer role to Telegram ID %d?",
	ConfirmBlock:     "Block Telegram ID %d and discard their current draft?",
	ConfirmRestore:   "Restore access for Telegram ID %d?",
	NoUsers:          "No managed users.",
	Organizer:        "Organizer",
	Guest:            "Guest",
	Requested:        "Host request pending",
	Blocked:          "Blocked",
	Block:            "Block",
	Restore:          "Restore",
	Full:             "All %d access slots are in use. Block an account to free a slot, then try again.",
	NoAccess:         "No active access",
	Approve:          "Approve",
	ConfirmApprove:   "Approve the host request from Telegram ID %d and grant organizer access?",
	Approved:         "Host request approved for Telegram ID %d.",
	GuestLink:        "This account already has guest access. Send them an admin access link to grant organizer access.",
	BlockedGuestLink: "This guest is blocked. Restore their access in Users before sending an admin access link.",
	PendingGuestLink: "This guest has a pending host request. Open their details in Users to approve it, or send them an admin access link.",
	NoLinks:          "No active links.",
	AnyUser:          "Any new user or existing guest",
	Expires:          "expires",
	Issued:           "This link grants full organizer access. It can be used once within 7 days and is shown only once. Share it privately.",
	Revoke:           "Revoke",
	ConfirmRevoke:    "Revoke this link?",
	LinkGone:         "This link is no longer active.",
	Revoked:          "Link #%d revoked.",
}

var AdminRU = AdminMessages{
	Panel:            "Управление доступом\nTelegram ID администратора: %d (нельзя изменить)\nАктивные аккаунты: %d/%d\nЗапросы на роль организатора: %d",
	Invite:           "Пригласить",
	Personal:         "Персональная ссылка",
	Users:            "Пользователи",
	Links:            "Ссылки",
	Add:              "Добавить пользователя",
	Back:             "К управлению доступом",
	AskGrant:         "Кому выдать доступ?",
	AskPersonal:      "Кто сможет воспользоваться ссылкой?",
	TargetInput:      "Перешлите сообщение пользователя из личного чата или группы либо введите его числовой Telegram ID.",
	Choose:           "Выбрать в Telegram",
	ChooseHint:       "Нажмите «Выбрать в Telegram», чтобы выбрать пользователя.",
	PickerPrompt:     "Выберите пользователя кнопкой внизу, перешлите его сообщение или введите его Telegram ID.",
	PickerFailed:     "Не удалось открыть список Telegram. Попробуйте ещё раз, перешлите сообщение или введите ID.",
	PickerClosed:     "Выбор в Telegram закрыт.",
	TargetPending:    "Пользователь уже выбран. Подтвердите выбор кнопкой выше или начните заново через /cancel.",
	TargetHidden:     "Telegram скрыл данные отправителя.",
	TargetOrigin:     "Не удалось определить отправителя. Сообщения от имени канала или чата не подходят.",
	TargetBot:        "Ботов выбрать нельзя.",
	TargetInvalid:    "Не удалось определить пользователя Telegram.",
	TargetBlocked:    "Этот пользователь заблокирован. Сначала восстановите доступ в разделе «Пользователи».",
	TargetOrganizer:  "У этого пользователя уже есть доступ организатора.",
	BadID:            "Введите корректный Telegram ID цифрами, без ведущих нулей.",
	AdminFixed:       "У администратора уже есть доступ. Его нельзя изменить здесь.",
	Confirm:          "Подтвердить",
	ConfirmGrant:     "Выдать доступ пользователю с Telegram ID %d?",
	ConfirmPersonal:  "Создать одноразовую ссылку, которая даст роль организатора пользователю с Telegram ID %d?",
	ConfirmBlock:     "Заблокировать Telegram ID %d и удалить текущий черновик пользователя?",
	ConfirmRestore:   "Восстановить доступ для Telegram ID %d?",
	NoUsers:          "Нет пользователей для управления.",
	Organizer:        "Организатор",
	Guest:            "Гость",
	Requested:        "Запрос на роль организатора",
	Blocked:          "Заблокирован",
	Block:            "Заблокировать",
	Restore:          "Восстановить",
	Full:             "Все %d мест заняты. Заблокируйте один аккаунт, чтобы освободить место, и повторите попытку.",
	NoAccess:         "Нет активного доступа",
	Approve:          "Одобрить",
	ConfirmApprove:   "Одобрить запрос пользователя с Telegram ID %d и дать ему доступ организатора?",
	Approved:         "Запрос пользователя с Telegram ID %d одобрен.",
	GuestLink:        "У этого пользователя уже есть гостевой доступ. Чтобы дать ему доступ организатора, отправьте ссылку доступа из панели администратора.",
	BlockedGuestLink: "Этот гость заблокирован. Восстановите доступ в разделе «Пользователи», прежде чем отправить ссылку доступа из панели администратора.",
	PendingGuestLink: "Этот гость запросил доступ организатора. Одобрите запрос в карточке пользователя или отправьте ссылку доступа из панели администратора.",
	NoLinks:          "Нет действующих ссылок.",
	AnyUser:          "Любой новый пользователь или действующий гость",
	Expires:          "действует до",
	Issued:           "Ссылка даёт полный доступ организатора. Её можно использовать один раз в течение 7 дней, и она показывается только один раз. Отправляйте её только в личных сообщениях.",
	Revoke:           "Отозвать",
	ConfirmRevoke:    "Отозвать эту ссылку?",
	LinkGone:         "Эта ссылка больше не действует.",
	Revoked:          "Ссылка №%d отозвана.",
}
