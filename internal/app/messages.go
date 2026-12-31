package app

import "strings"

type messages struct {
	home, homeLabel, newEvent, events, settings, useMenu, noEvents   string
	languagePrompt, russian, english, auto                           string
	back, prev, next, cancel, denied, stale, storageError            string
	askTitle, owner, ownerTag                                        string
	invite, manual, people, ttl, spend, scan, balance, history       string
	eventCurrency, changeCurrency, askCurrency, badCurrency          string
	currencyLocked, currencyChanged                                  string
	askInvite, askTTL, badTTL, ttlSet, inviteLink, badInvite, joined string
	chooseSponsor, askManual, addedPerson, badName                   string
	pendingTag, sponsorTag, removedTag, reissue, removePerson        string
	kickWarning, confirmKick, kicked                                 string
	askSpend, badExpense, savedExpense, alreadySaved                 string
	noExpenses, noTransfers, transfer                                string
	askPhoto, scanQuota, scanUnreadable, scanUnavailable             string
	scanCurrencyMismatch, scanUnsupportedCurrency                    string
	excludedTag, receiptTotals, askExclusions, badExclusions         string
	emptyReceipt, confirmReceipt, receiptComment                     string
}

func localized(override, telegramLanguage string) *messages {
	if override == "" {
		override, _, _ = strings.Cut(strings.ToLower(telegramLanguage), "-")
	}
	if override == "ru" {
		return &ru
	}
	return &en
}

var en = messages{
	home:            "Split expenses with your group. Choose an action:",
	homeLabel:       "Home",
	newEvent:        "New event",
	events:          "My events",
	settings:        "Settings",
	useMenu:         "Use the menu to choose what to do next.",
	noEvents:        "You don't have any events yet.",
	languagePrompt:  "Choose your language. Auto uses your Telegram language.",
	russian:         "Русский",
	english:         "English",
	auto:            "Auto",
	back:            "Back to event",
	prev:            "Previous",
	next:            "Next",
	cancel:          "Cancel",
	denied:          "This event or action is unavailable to you.",
	stale:           "This button is no longer valid. Use the latest menu or prompt.",
	storageError:    "Couldn't complete the request right now. Please try again later.",
	askTitle:        "Send the event title (1–64 characters).",
	owner:           "Owner",
	ownerTag:        " (owner)",
	invite:          "Invite someone",
	manual:          "Add a guest without Telegram",
	people:          "Participants",
	ttl:             "Invite expiry",
	spend:           "Enter expense manually",
	scan:            "Scan a receipt",
	balance:         "Balance",
	history:         "Expense history",
	askInvite:       "Send the name of the person you want to invite (1–48 characters). They'll be included in expense splits as soon as the link is created, even before they join.",
	askTTL:          "New invite links are currently valid for %d day(s). Send a whole number from 1 to 365. Existing links will keep their expiry.",
	badTTL:          "Enter a whole number from 1 to 365.",
	ttlSet:          "New invite links will be valid for %d day(s).",
	inviteLink:      "Share this single-use invite:\nEvent: %s\nParticipant: %s\n%s\nExpires: %s",
	badInvite:       "This invite is invalid, expired or already used. If you haven't joined, ask the owner for a new link.",
	joined:          "You joined the event.",
	chooseSponsor:   "Choose who will cover the guest's share.",
	askManual:       "Send the guest's name (1–48 characters). %s will cover their share.",
	addedPerson:     "Guest added.",
	badName:         "Use a unique participant name of 1–48 characters.",
	pendingTag:      " (invite pending)",
	sponsorTag:      " (share billed to %s)",
	removedTag:      " (removed)",
	reissue:         "Reissue link: %s",
	removePerson:    "Remove: %s",
	kickWarning:     "Remove %s? Any guests whose shares they cover will also be removed, and pending links will be revoked. Past shares and balances will not change.",
	confirmKick:     "Confirm removal",
	kicked:          "Participant removed. Past shares were kept.",
	askSpend:        "Send the amount in %s followed by a comment, for example: %s food. The comment is required (1–160 characters).",
	badExpense:      "Expense not saved. Check the amount and comment (1–160 characters).",
	savedExpense:    "Expense saved: %s.",
	alreadySaved:    "This expense was already saved.",
	noExpenses:      "There are no expenses yet.",
	noTransfers:     "No payments are needed.",
	transfer:        "%s pays %s: %s\n",
	askPhoto:        "Send the whole receipt as a photo or a PNG/JPEG file. Keep the QR code visible if there is one. Event currency (ISO): %s.\n\nThe bot first reads the QR code locally. If fiscal lookup is enabled, the bot may send only the fiscal data from the QR code to proverkacheka.com, and only for RUB receipts. The photo goes to OpenAI only if the bot can't get the list of items from the QR code or fiscal lookup.\n\nIf you'd rather not share the receipt, you can enter the expense manually instead.",
	scanQuota:       "Receipt scanning is paused because the OpenAI quota or billing budget was reached. You can enter the expense manually.",
	scanUnreadable:  "Couldn't read the receipt. Try a higher-quality photo: keep the whole receipt in focus and use good lighting. You can also enter the expense manually.",
	scanUnavailable: "Receipt scanning is temporarily unavailable. Try again later or enter the expense manually.",
	excludedTag:     " (excluded)",
	receiptTotals:   "\nReceipt total: %s\nRemaining total: %s\n",
	askExclusions:   "Send the item numbers to exclude, separated by commas (e.g. 2, 3). Each message replaces the list; send 0 to include everything.",
	badExclusions:   "Enter numbers from the list separated by commas, or 0 to include everything.",
	emptyReceipt:    "Include at least one item to save this expense.",
	confirmReceipt:  "Confirm and save %s",
	receiptComment:  "Receipt",

	eventCurrency:           "Currency: %s",
	changeCurrency:          "Change currency",
	askCurrency:             "Current currency: %s. Send a three-letter ISO currency code, for example USD, EUR or JPY.",
	badCurrency:             "Currency not changed. Send a valid three-letter ISO code, for example USD, EUR or JPY.",
	currencyLocked:          "The currency can't be changed after the first expense is saved.",
	currencyChanged:         "Nothing was saved. The event currency changed. Start the expense again.",
	scanCurrencyMismatch:    "The receipt currency doesn't match the event currency (%s). Nothing was saved. You can enter the expense manually.",
	scanUnsupportedCurrency: "Receipt scanning isn't supported for %s. Enter the expense manually.",
}

var ru = messages{
	home:            "Разделяйте расходы с участниками. Выберите действие:",
	homeLabel:       "Главное меню",
	newEvent:        "Новое событие",
	events:          "Мои события",
	settings:        "Настройки",
	useMenu:         "Выберите следующее действие в меню.",
	noEvents:        "У вас пока нет событий.",
	languagePrompt:  "Выберите язык. Режим «Авто» использует язык Telegram.",
	russian:         "Русский",
	english:         "English",
	auto:            "Авто",
	back:            "К событию",
	prev:            "Назад",
	next:            "Далее",
	cancel:          "Отмена",
	denied:          "Это событие или действие вам недоступно.",
	stale:           "Эта кнопка больше не действует. Используйте последнее меню или сообщение бота.",
	storageError:    "Не удалось выполнить запрос. Попробуйте позже.",
	askTitle:        "Отправьте название события (1–64 символа).",
	owner:           "Организатор",
	ownerTag:        " (организатор)",
	invite:          "Пригласить участника",
	manual:          "Добавить без Telegram",
	people:          "Участники",
	ttl:             "Срок действия приглашений",
	spend:           "Ввести расход вручную",
	scan:            "Распознать чек",
	balance:         "Баланс",
	history:         "История расходов",
	askInvite:       "Отправьте имя того, кого хотите пригласить (1–48 символов). Как только ссылка будет создана, участник будет учитываться при делении расходов, даже если ещё не присоединился.",
	askTTL:          "Текущий срок для новых ссылок: %d дн. Отправьте целое число от 1 до 365. Срок действующих ссылок не изменится.",
	badTTL:          "Введите целое число от 1 до 365.",
	ttlSet:          "Срок действия новых ссылок: %d дн.",
	inviteLink:      "Перешлите одноразовое приглашение:\nСобытие: %s\nУчастник: %s\n%s\nДействует до: %s",
	badInvite:       "Приглашение недействительно, истекло или уже использовано. Если вы ещё не вступили, попросите организатора прислать новую ссылку.",
	joined:          "Вы присоединились к событию.",
	chooseSponsor:   "Выберите, кто будет оплачивать долю нового участника.",
	askManual:       "Отправьте имя нового участника (1–48 символов). Его долю оплатит %s.",
	addedPerson:     "Участник добавлен.",
	badName:         "Укажите уникальное имя участника длиной от 1 до 48 символов.",
	pendingTag:      " (ожидает вступления)",
	sponsorTag:      " (долю оплачивает %s)",
	removedTag:      " (удалён)",
	reissue:         "Перевыпустить ссылку: %s",
	removePerson:    "Удалить: %s",
	kickWarning:     "Удалить участника %s? Участники, чьи доли он оплачивает, тоже будут удалены, а неиспользованные ссылки отозваны. Прошлые доли и баланс не изменятся.",
	confirmKick:     "Подтвердить удаление",
	kicked:          "Участник удалён. Прошлые доли сохранены.",
	askSpend:        "Отправьте сумму в %s и комментарий, например: %s еда. Комментарий обязателен (1–160 символов).",
	badExpense:      "Расход не сохранён. Проверьте сумму и комментарий (1–160 символов).",
	savedExpense:    "Расход сохранён: %s.",
	alreadySaved:    "Этот расход уже сохранён.",
	noExpenses:      "Расходов пока нет.",
	noTransfers:     "Переводить деньги не нужно.",
	transfer:        "%s → %s: %s\n",
	askPhoto:        "Отправьте чек целиком: фото или файл PNG/JPEG. Если на чеке есть QR-код, убедитесь, что он виден. Валюта события (ISO): %s.\n\nСначала бот считывает QR-код локально. Если включена проверка чеков, бот может отправить на proverkacheka.com только фискальные данные из QR-кода и только для чеков в RUB. Фото отправляется в OpenAI, только если не удалось получить список позиций из QR-кода или через сервис проверки.\n\nЕсли не хотите отправлять чек, можно ввести расход вручную.",
	scanQuota:       "Распознавание чеков приостановлено: исчерпана квота или бюджет OpenAI. Расход можно ввести вручную.",
	scanUnreadable:  "Не удалось прочитать чек. Попробуйте сделать фото лучшего качества: снимите чек целиком при хорошем освещении и проверьте резкость. Можно также ввести расход вручную.",
	scanUnavailable: "Распознавание чеков временно недоступно. Попробуйте позже или введите расход вручную.",
	excludedTag:     " (исключено)",
	receiptTotals:   "\nСумма чека: %s\nСумма к учёту: %s\n",
	askExclusions:   "Отправьте номера позиций для исключения через запятую (например, 2, 3). Новый список заменяет предыдущий. Чтобы учесть всё, отправьте 0.",
	badExclusions:   "Введите номера позиций через запятую или 0, чтобы учесть всё.",
	emptyReceipt:    "Чтобы сохранить расход, оставьте хотя бы одну позицию.",
	confirmReceipt:  "Подтвердить и сохранить %s",
	receiptComment:  "Чек",

	eventCurrency:           "Валюта: %s",
	changeCurrency:          "Изменить валюту",
	askCurrency:             "Текущая валюта: %s. Отправьте трёхбуквенный код ISO, например USD, EUR или JPY.",
	badCurrency:             "Валюта не изменена. Отправьте действительный трёхбуквенный код ISO, например USD, EUR или JPY.",
	currencyLocked:          "После сохранения первого расхода валюту изменить нельзя.",
	currencyChanged:         "Ничего не сохранено: валюта события изменилась. Начните ввод расхода заново.",
	scanCurrencyMismatch:    "Валюта чека не совпадает с валютой события (%s). Ничего не сохранено. Расход можно ввести вручную.",
	scanUnsupportedCurrency: "Распознавание чеков в %s не поддерживается. Введите расход вручную.",
}
