package i18n

import "strings"

type Messages struct {
	Home, HomeLabel, NewEvent, Events, Settings, UseMenu, NoEvents     string
	RecentEvents, HomeEmpty                                            string
	LanguagePrompt, Russian, English, Auto                             string
	Back, Prev, Next, Cancel, Denied, Stale, StorageError              string
	AskTitle, Owner, OwnerTag                                          string
	Invite, Manual, People, Ttl, Spend, Scan, Balance, History         string
	EventCurrency, ChangeCurrency, AskCurrency, BadCurrency            string
	CurrencyLocked, CurrencyChanged                                    string
	ShortExpense, ShortHistory, ShortPeople, InviteHint, EventSettings string
	ActiveParticipants, TotalSpent, ViewerPaid, ViewerShare            string
	ViewerIsOwed, ViewerOwes, ViewerSettled, LinkDay, LinkDays         string
	AskInvite, AskTTL, BadTTL, TtlSet, InviteLink, BadInvite, Joined   string
	AccessRequired, AccessFull                                         string
	ChooseSponsor, AskManual, AddedPerson, BadName                     string
	PendingTag, SponsorTag, RemovedTag, Reissue, RemovePerson          string
	KickWarning, ConfirmKick, Kicked                                   string
	AskSpend, BadExpense, SavedExpense, AlreadySaved                   string
	NoExpenses, NoTransfers, Transfer                                  string
	AskPhoto, ScanQuota, ScanUnreadable, ScanUnavailable               string
	ReceiptPrivacy, PhotoDisclosure, BackToScan                        string
	ScanCurrencyMismatch, ScanUnsupportedCurrency                      string
	ExcludedTag, ReceiptTotals, AskExclusions, BadExclusions           string
	EmptyReceipt, ConfirmReceipt, ReceiptComment                       string
}

func Localized(override, telegramLanguage string) *Messages {
	if override == "" {
		override, _, _ = strings.Cut(strings.ToLower(telegramLanguage), "-")
	}
	if override == "ru" {
		return &RU
	}
	return &EN
}

var EN = Messages{
	Home:            "Split expenses",
	HomeLabel:       "Home",
	NewEvent:        "New event",
	Events:          "My events",
	Settings:        "Settings",
	UseMenu:         "Use the menu to choose what to do next.",
	NoEvents:        "You don't have any events yet.",
	RecentEvents:    "Recent events",
	HomeEmpty:       "No events yet. Create one to start splitting expenses, or open an invite link.",
	LanguagePrompt:  "Choose your language. Auto uses your Telegram language.",
	Russian:         "Русский",
	English:         "English",
	Auto:            "Auto",
	Back:            "Back to event",
	Prev:            "Previous",
	Next:            "Next",
	Cancel:          "Cancel",
	Denied:          "This event or action is unavailable to you.",
	Stale:           "This button is no longer valid. Use the latest menu or prompt.",
	StorageError:    "Couldn't complete the request right now. Please try again later.",
	AskTitle:        "Send the event title (1–64 characters).",
	Owner:           "Owner",
	OwnerTag:        " (owner)",
	Invite:          "Invite someone",
	Manual:          "Add a guest without Telegram",
	People:          "Participants",
	Ttl:             "Invite expiry",
	Spend:           "Enter expense manually",
	Scan:            "Receipt",
	Balance:         "Balance",
	History:         "Expense history",
	AskInvite:       "Send the name of the person you want to invite (1–48 characters). They'll be included in expense splits as soon as the link is created, even before they join.",
	AskTTL:          "New invite links are currently valid for %d day(s). Send a whole number from 1 to 365. Existing links will keep their expiry.",
	BadTTL:          "Enter a whole number from 1 to 365.",
	TtlSet:          "New invite links will be valid for %d day(s).",
	InviteLink:      "Share this single-use invite privately with the intended participant. It gives access only to this event.\nEvent: %s\nParticipant: %s\n%s\nExpires: %s",
	BadInvite:       "This invite is invalid, expired, already used or unavailable to you. Ask the sender for a new link if you still need access.",
	Joined:          "You joined the event.",
	AccessRequired:  "You need an invitation to use this bot. Your Telegram ID: %d. Ask the administrator for a bot access invite or the event organizer for a private event link. An event link gives access only to that event. Open the link in this private chat and don't forward it.",
	AccessFull:      "The bot has reached its limit of %d active accounts. Your invite was not used. Try the same link again when a spot opens, or contact the administrator.",
	ChooseSponsor:   "Choose who will cover the guest's share.",
	AskManual:       "Send the guest's name (1–48 characters). %s will cover their share.",
	AddedPerson:     "Guest added.",
	BadName:         "Use a unique participant name of 1–48 characters.",
	PendingTag:      " (invite pending)",
	SponsorTag:      " (share billed to %s)",
	RemovedTag:      " (removed)",
	Reissue:         "Reissue link: %s",
	RemovePerson:    "Remove: %s",
	KickWarning:     "Remove %s? Any guests whose shares they cover will also be removed, and pending links will be revoked. Past shares and balances will not change.",
	ConfirmKick:     "Confirm removal",
	Kicked:          "Participant removed. Past shares were kept.",
	AskSpend:        "Send the amount in %s followed by a comment, for example: %s food. The comment is required (1–160 characters).",
	BadExpense:      "Expense not saved. Check the amount and comment (1–160 characters).",
	SavedExpense:    "Expense saved: %s.",
	AlreadySaved:    "This expense was already saved.",
	NoExpenses:      "There are no expenses yet.",
	NoTransfers:     "No payments are needed.",
	Transfer:        "%s pays %s: %s\n",
	AskPhoto:        "Event currency (ISO): %s.\nSend the whole receipt as a photo or PNG/JPEG file. Keep any QR code visible.\n\nThe bot reads the QR locally first (optional RUB lookup). It sends the photo to OpenAI only if it can't get the items. You can enter the expense manually.",
	ReceiptPrivacy:  "Receipt privacy",
	PhotoDisclosure: "Send the whole receipt as a photo or a PNG/JPEG file. Keep the QR code visible if there is one. Event currency (ISO): %s.\n\nThe bot first reads the QR code locally. If fiscal lookup is enabled, the bot may send only the fiscal data from the QR code to proverkacheka.com, and only for RUB receipts. The photo goes to OpenAI only if the bot can't get the list of items from the QR code or fiscal lookup.\n\nWhen you save a receipt, the bot keeps all items, including excluded ones, and previous revisions so you can restore them in the editor. Other participants see only included items in the bot. Receipt images aren't stored in the database. Deleting the expense removes it from balances, but you can restore it from history. The receipt author or event organizer can permanently delete the expense and all its items and revisions from the event, with no way to restore them.\n\nIf you'd rather not share the receipt, you can enter the expense manually instead.",
	BackToScan:      "Back to scan",
	ScanQuota:       "Receipt scanning is paused because the OpenAI quota or billing budget was reached. You can enter the expense manually.",
	ScanUnreadable:  "Couldn't read the receipt. Try a higher-quality photo: keep the whole receipt in focus and use good lighting. You can also enter the expense manually.",
	ScanUnavailable: "Receipt scanning is temporarily unavailable. Try again later or enter the expense manually.",
	ExcludedTag:     " (excluded)",
	ReceiptTotals:   "\nReceipt total: %s\nRemaining total: %s\n",
	AskExclusions:   "Send the item numbers to exclude, separated by commas (e.g. 2, 3). Each message replaces the list; send 0 to include everything.",
	BadExclusions:   "Enter numbers from the list separated by commas, or 0 to include everything.",
	EmptyReceipt:    "Include at least one item to save this expense.",
	ConfirmReceipt:  "Confirm and save %s",
	ReceiptComment:  "Receipt",

	EventCurrency:           "Currency: %s",
	ShortExpense:            "Expense",
	ShortHistory:            "History",
	ShortPeople:             "People",
	InviteHint:              "Invite someone to split expenses with you.",
	EventSettings:           "Event settings",
	ActiveParticipants:      "Participants: %d",
	TotalSpent:              "Total spent: %s",
	ViewerPaid:              "You paid: %s",
	ViewerShare:             "Your share: %s",
	ViewerIsOwed:            "You are owed %s",
	ViewerOwes:              "You owe %s",
	ViewerSettled:           "Nothing owed",
	LinkDay:                 "New invite links: %d day",
	LinkDays:                "New invite links: %d days",
	ChangeCurrency:          "Change currency",
	AskCurrency:             "Current currency: %s. Send a three-letter ISO currency code, for example USD, EUR or JPY.",
	BadCurrency:             "Currency not changed. Send a valid three-letter ISO code, for example USD, EUR or JPY.",
	CurrencyLocked:          "The currency can't be changed while the event history contains expenses.",
	CurrencyChanged:         "Nothing was saved. The event currency changed. Start the expense again.",
	ScanCurrencyMismatch:    "The receipt currency doesn't match the event currency (%s). Nothing was saved. You can enter the expense manually.",
	ScanUnsupportedCurrency: "Receipt scanning isn't supported for %s. Enter the expense manually.",
}

var RU = Messages{
	Home:            "Совместные расходы",
	HomeLabel:       "Главное меню",
	NewEvent:        "Новое событие",
	Events:          "Мои события",
	Settings:        "Настройки",
	UseMenu:         "Выберите следующее действие в меню.",
	NoEvents:        "У вас пока нет событий.",
	RecentEvents:    "Недавние события",
	HomeEmpty:       "Событий пока нет. Создайте событие или откройте ссылку-приглашение.",
	LanguagePrompt:  "Выберите язык. Режим «Авто» использует язык Telegram.",
	Russian:         "Русский",
	English:         "English",
	Auto:            "Авто",
	Back:            "К событию",
	Prev:            "Назад",
	Next:            "Далее",
	Cancel:          "Отмена",
	Denied:          "Это событие или действие вам недоступно.",
	Stale:           "Эта кнопка больше не действует. Используйте последнее меню или сообщение бота.",
	StorageError:    "Не удалось выполнить запрос. Попробуйте позже.",
	AskTitle:        "Отправьте название события (1–64 символа).",
	Owner:           "Организатор",
	OwnerTag:        " (организатор)",
	Invite:          "Пригласить участника",
	Manual:          "Добавить без Telegram",
	People:          "Участники",
	Ttl:             "Срок действия приглашений",
	Spend:           "Ввести расход вручную",
	Scan:            "Чек",
	Balance:         "Баланс",
	History:         "История расходов",
	AskInvite:       "Отправьте имя того, кого хотите пригласить (1–48 символов). Как только ссылка будет создана, участник будет учитываться при делении расходов, даже если ещё не присоединился.",
	AskTTL:          "Текущий срок для новых ссылок: %d дн. Отправьте целое число от 1 до 365. Срок действующих ссылок не изменится.",
	BadTTL:          "Введите целое число от 1 до 365.",
	TtlSet:          "Срок действия новых ссылок: %d дн.",
	InviteLink:      "Отправьте одноразовое приглашение только этому участнику в личном чате. Ссылка даёт доступ только к этому событию.\nСобытие: %s\nУчастник: %s\n%s\nДействует до: %s",
	BadInvite:       "Приглашение недействительно, истекло, уже использовано или недоступно вам. Если вам всё ещё нужен доступ, попросите отправителя прислать новую ссылку.",
	Joined:          "Вы присоединились к событию.",
	AccessRequired:  "Для доступа к боту нужно приглашение. Ваш ID в Telegram: %d. Попросите администратора прислать приглашение в бот или организатора — личную ссылку на событие. Такая ссылка даёт доступ только к этому событию. Откройте её в этом личном чате и не пересылайте другим.",
	AccessFull:      "В боте достигнут лимит в %d активных аккаунтов. Приглашение не использовано. Попробуйте открыть ту же ссылку, когда освободится место, или обратитесь к администратору.",
	ChooseSponsor:   "Выберите, кто будет оплачивать долю нового участника.",
	AskManual:       "Отправьте имя нового участника (1–48 символов). Его долю оплатит %s.",
	AddedPerson:     "Участник добавлен.",
	BadName:         "Укажите уникальное имя участника длиной от 1 до 48 символов.",
	PendingTag:      " (ожидает вступления)",
	SponsorTag:      " (долю оплачивает %s)",
	RemovedTag:      " (удалён)",
	Reissue:         "Перевыпустить ссылку: %s",
	RemovePerson:    "Удалить: %s",
	KickWarning:     "Удалить участника %s? Участники, чьи доли он оплачивает, тоже будут удалены, а неиспользованные ссылки отозваны. Прошлые доли и баланс не изменятся.",
	ConfirmKick:     "Подтвердить удаление",
	Kicked:          "Участник удалён. Прошлые доли сохранены.",
	AskSpend:        "Отправьте сумму в %s и комментарий, например: %s еда. Комментарий обязателен (1–160 символов).",
	BadExpense:      "Расход не сохранён. Проверьте сумму и комментарий (1–160 символов).",
	SavedExpense:    "Расход сохранён: %s.",
	AlreadySaved:    "Этот расход уже сохранён.",
	NoExpenses:      "Расходов пока нет.",
	NoTransfers:     "Переводить деньги не нужно.",
	Transfer:        "%s → %s: %s\n",
	AskPhoto:        "Валюта события (ISO): %s.\nПришлите чек целиком: фото или файл PNG/JPEG. Не обрезайте QR-код, если он есть.\n\nСначала бот читает QR-код локально (для RUB возможна проверка). Фото попадёт в OpenAI, только если не найдены позиции. Расход можно ввести вручную.",
	ReceiptPrivacy:  "Данные чека",
	PhotoDisclosure: "Отправьте чек целиком: фото или файл PNG/JPEG. Если на чеке есть QR-код, убедитесь, что он виден. Валюта события (ISO): %s.\n\nСначала бот считывает QR-код локально. Если включена проверка чеков, бот может отправить на proverkacheka.com только фискальные данные из QR-кода и только для чеков в RUB. Фото отправляется в OpenAI, только если не удалось получить список позиций из QR-кода или через сервис проверки.\n\nКогда вы сохраняете чек, бот хранит все позиции, включая исключённые, и предыдущие версии, чтобы их можно было восстановить в редакторе. Другие участники видят в боте только включённые позиции. Изображения чеков не хранятся в базе данных. Удалённый расход не учитывается в балансах, но его можно восстановить из истории. Автор чека или организатор события может удалить расход из события вместе со всеми позициями и версиями без возможности восстановления.\n\nЕсли не хотите отправлять чек, можно ввести расход вручную.",
	BackToScan:      "К отправке чека",
	ScanQuota:       "Распознавание чеков приостановлено: исчерпана квота или бюджет OpenAI. Расход можно ввести вручную.",
	ScanUnreadable:  "Не удалось прочитать чек. Попробуйте сделать фото лучшего качества: снимите чек целиком при хорошем освещении и проверьте резкость. Можно также ввести расход вручную.",
	ScanUnavailable: "Распознавание чеков временно недоступно. Попробуйте позже или введите расход вручную.",
	ExcludedTag:     " (исключено)",
	ReceiptTotals:   "\nСумма чека: %s\nСумма к учёту: %s\n",
	AskExclusions:   "Отправьте номера позиций для исключения через запятую (например, 2, 3). Новый список заменяет предыдущий. Чтобы учесть всё, отправьте 0.",
	BadExclusions:   "Введите номера позиций через запятую или 0, чтобы учесть всё.",
	EmptyReceipt:    "Чтобы сохранить расход, оставьте хотя бы одну позицию.",
	ConfirmReceipt:  "Подтвердить и сохранить %s",
	ReceiptComment:  "Чек",

	EventCurrency:           "Валюта: %s",
	ShortExpense:            "Расход",
	ShortHistory:            "История",
	ShortPeople:             "Участники",
	InviteHint:              "Пригласите тех, с кем хотите разделить расходы.",
	EventSettings:           "Настройки события",
	ActiveParticipants:      "Участники: %d",
	TotalSpent:              "Всего расходов: %s",
	ViewerPaid:              "Вы оплатили: %s",
	ViewerShare:             "Ваша доля: %s",
	ViewerIsOwed:            "Вам должны %s",
	ViewerOwes:              "Вы должны %s",
	ViewerSettled:           "Долгов нет",
	LinkDay:                 "Срок новых ссылок: %d дн.",
	LinkDays:                "Срок новых ссылок: %d дн.",
	ChangeCurrency:          "Изменить валюту",
	AskCurrency:             "Текущая валюта: %s. Отправьте трёхбуквенный код ISO, например USD, EUR или JPY.",
	BadCurrency:             "Валюта не изменена. Отправьте действительный трёхбуквенный код ISO, например USD, EUR или JPY.",
	CurrencyLocked:          "Валюту нельзя изменить, пока в истории события есть расходы.",
	CurrencyChanged:         "Ничего не сохранено: валюта события изменилась. Начните ввод расхода заново.",
	ScanCurrencyMismatch:    "Валюта чека не совпадает с валютой события (%s). Ничего не сохранено. Расход можно ввести вручную.",
	ScanUnsupportedCurrency: "Распознавание чеков в %s не поддерживается. Введите расход вручную.",
}
