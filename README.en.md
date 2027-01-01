# Expense Splitter Bot

[Русский](README.md) · [Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md)

Split expenses in private Telegram chats. Each event has its own currency, guest list, expenses and suggested transfers. The bot does not move money or convert currencies.

## Run with Docker Compose

Copy `.env.example` to `.env` if you do not already have one. Set `TG_ADMIN_ID` to your numeric Telegram user ID (see [Private access](#private-access)), `TG_BOT_API_KEY` from BotFather and `CHATGPT_API_KEY` for OpenAI receipt recognition. Manual expenses and itemized QR codes work without an OpenAI key. `OPENAI_MODEL` defaults to `gpt-6.2-sol`; use a model supporting images and structured outputs. Never commit `.env` or publish expanded Compose configuration.

```sh
docker compose up -d --build bot
docker compose ps
docker compose logs --tail 20 bot
```

Open the bot shown in the logs and send `/start`. Run only one bot process, using long polling with no active webhook. No inbound port is required. If the default subnet overlaps another network, set `BOT_SUBNET` to an unused subnet.

## Telegram Mini App

Chat remains fully usable. Tap **Events in app** in `/menu` or **Event overview** on the event dashboard for history, transfers and statistics. **More → Snapshot** shows a point-in-time view in chat with a UTC timestamp. If Telegram rejects the widget, the bot shows the ordinary overview instead.

1. Send a receipt in chat, then tap **Open editor** on its preview. Keep the chat draft active until you save. No second scan is needed, and the bot confirms the save in chat. The payer can also reopen a saved receipt from history.
2. Search for a product, keep e.g. five of six bottles and select just the people sharing that row. All untargeted rows split as one total across everyone. Sponsored shares go to the original sponsor. Edits use the original group; legacy receipts without a seat snapshot do not offer targeting.
3. Tap **Review** to compare the full receipt total with the shared total for a new receipt, or the previously saved total with the new shared total for an existing receipt. Equal totals are shown once. The details scroll separately from the bottom action bar. Check the total and what others will see: only the payer sees excluded rows.

For a new receipt in the app, start by choosing a PNG or JPEG up to 20 MiB from your device. The file is uploaded only when you tap **Send photo**. If needed, the app prepares a JPEG copy on your device to fit the 10 MiB and 16 megapixel upload limits without changing the original. If processing is unavailable, send the file in chat instead. You can also scan a QR code with Telegram’s camera where supported or expand the field to paste the QR contents manually. Neither QR option uses OCR. The Mini App allows 5 photos per 10 minutes and 15 QR codes per minute per account. Chat and the Mini App share two concurrent scan slots. These in-memory limits do not enforce a monthly spending cap.

After saving changes made directly in the Mini App, the bot tries to refresh the dashboard in place only if it is still the current chat card for that event and the bot has tracked it since startup. After a restart or if Telegram refuses the edit, saved changes are still there: reopen the event from `/events`.

The administrator can review requests, approve organizers, block users and restore access in the app. Use `/admin` in chat to issue or revoke bot invitations.

### Server setup

Leaving `MINI_APP_URL` empty disables HTTP by default. For existing Traefik installations with the external `web` network, `websecure` entry point, `letsencrypt` resolver and DNS pointing to the server, replace the example hostname below. Before migrating, stop the old instance, back up `events` and transfer its data before starting. Never run two pollers with the same token.

```sh
MINI_APP_HOST=split.example.com docker compose -f compose.yaml -f compose.traefik.yaml up -d --build bot
curl -fsS https://split.example.com/healthz
```

Persist `MINI_APP_HOST` in `.env` and use both Compose files for subsequent deployments. With a different reverse proxy set `MINI_APP_URL=https://split.example.com` without a trailing slash and route HTTPS to `bot:8080`. No host port is needed. Go serves the React/TypeScript build from `web` and verifies Telegram `initData` in `internal/adapters/telegram/miniapp/http`. A direct link does not authorize access. Reopen from chat after an hour. Keep authorization headers and request bodies out of logs.

## Private access

Set `TG_ADMIN_ID` in `.env` to the sole administrator’s numeric Telegram user ID. The bot refuses to start without a valid ID. Back up the data volume before upgrading. The SQLite schema v4 migration preserves events, expenses and existing grants. For navigation across restarts, the bot stores the last keyboard message ID per chat, not the message text. Legacy membership alone does not grant access.

Open `/admin` in a private chat or use the administrator button in `/menu`:

- **Personal link** binds the invitation to a Telegram ID. Prefer this if a link might be forwarded. A friend can send `/start` to see their own ID.
- **Invite** issues a one-use organizer link. An existing guest can also use it. Share privately. Both admin links expire after seven days and can be revoked while pending. Only a hash is stored.
- **Add by ID or forward** grants access directly after confirmation. Use **Users** to block or restore access. A new invitation cannot override a block. Blocking does not remove someone from events or change their debts.

**An event link grants guest access to that event only.** Press Start to record expenses, submit receipts and see participants, history and balances. Another event requires another invitation. Guests cannot create events or invite friends. Removing a guest from their final event releases the slot. Organizers retain their existing rights when joining an event. No link overrides a block.

**Without typing an ID.** In your private chat with the bot, open `/admin` → **Add by ID or forward** or **Personal link**. Forward one message the person wrote in a private or group chat, or use the Telegram user chooser. Check the original author and ID before confirming. The first action grants organizer access directly; the second gives you a personal invite to send to that person.

Hidden senders, anonymous group admins and posts on behalf of a channel do not expose a personal ID. Use the chooser or enter the ID instead. Copied text has no author metadata. The bot ignores messages delivered to groups. For guests of one event, use the invitation from the event’s participant list rather than `/admin`.

**Becoming an organizer.** A guest can request hosting rights from `/menu`. The administrator opens `/admin` → **Users**, selects the person, taps **Approve** and confirms. The guest can then create events and invite friends from `/menu`. A personal admin invitation also upgrades a guest. Hosting does not grant admin privileges.

The `/admin` panel shows occupancy across **50 active Telegram accounts**, including the administrator, organizers and guests. Each account counts once across all events. Pending invitations, manual participants and blocked users do not take a slot. At capacity, new grants and restorations stop, but existing users can still join events or become organizers. An unused link can be retried after a slot opens if it has not expired.

The user limit does not cap recognition costs. Successful itemized QR lookup skips OpenAI. Image recognition can incur paid retries. When the API reports an exhausted budget, the bot stops retrying and offers manual entry.

## Getting around

Use the most recent message with buttons. The bot edits the current card in place or removes buttons from the previous card after sending a new one. Message text, invitations and history remain. If Telegram refuses to edit an older message, reopen the event from `/events` or return home with `/menu`. Bots cannot fetch past chat history to remove all pre-upgrade keyboards at once.

`/menu` shows up to three recent events. `/events` lists all of them. The event dashboard shows group spending, what you paid, your share and what you owe or should get back. It has **Expense**, **Receipt**, **Balance**, **History** and **More**. Next to **More** is **Event overview** when the Mini App is enabled, or **My events** otherwise. If the owner is the only active participant and there are no active expenses, they also get an **Invite someone** shortcut.

**More** contains **People**, **Settings** for the owner, **Snapshot** when the Mini App is enabled, **My events** and **Home**. **Balance** lists your own transfers first, and **History** starts with the latest expenses. In **People**, select a name for member actions. Event settings control currency and invite expiry, while `/settings` changes your personal language.

## Split a trip

1. Create a new event. The initial currency comes from the region in the organizer’s Telegram language tag, or the likely region for that language. The fallback is USD. Check the currency displayed on the event screen: the owner can change it with a three-letter ISO 4217 code **while expense history is empty**. Changing the interface language does not change the currency. Older events with no currency field retain RUB.
2. Invite each friend by name. Send their one-time link privately. The first eligible user to redeem it takes that seat. New links last seven days by default, configurable from 1 to 365 days. Reissuing a link invalidates the previous one. Invited friends count in splits immediately, even before joining. Expiration does not remove a seat.
3. For a guest without Telegram, select the person responsible for their share. For example, if you pay `90 dinner` in a EUR event with one friend and their guest, the friend owes you 60 EUR. Removing a payer also removes their guests from future splits. Membership changes alone do not recalculate past shares.
4. Enter what you paid as an amount and a required comment. You can also send the amount first, edit it and then send the comment. Both `.` and `,` mean a decimal separator, never a thousands separator. Precision follows the currency: `1200 taxi` for JPY, `12.50 lunch` for USD, `4.275 coffee` for KWD. Amounts are stored in integer minor units. Leftover units go to the earliest active seats in join-list order.
5. Alternatively, send the receipt, preferably as an uncompressed file. Each page shows five items with a running total for the whole receipt. Confirm to save or use `/cancel` to discard.
   - To share five of six bottles, tap `−` on the water row. At 69.99 each, the group pays 349.95 instead of 419.94. Tap `+` to add one back. The bot prorates the discounted line total and rounds once to the currency’s smallest unit.
   - Tap an item to exclude or restore the entire line. You can also send row numbers to exclude, e.g. `2, 4`; `0` restores everything.
   - To correct a misread name, purchase quantity or net line total, tap **Edit**, choose an item on the current page and select the field to correct. Correcting the purchase quantity keeps the original line total. Fractional weights count as a single line.
6. Check expense history and balances to see who should pay whom.

Use `/settings` to choose English, Russian or automatic language selection. The automatic setting selects Russian for `ru` and English otherwise.

## Correct a saved expense

> **Upgrading:** Back up `/data` first. An older bot would count deleted expenses again and could overwrite revision data when saving events. For rollback, use a separate copy of the pre-upgrade backup.

Open **History → expense number → Edit**. Only the original payer can edit, temporarily remove or restore an expense while they remain a member.

- **Receipt:** Tap a row to exclude or restore it. Use `−` and `+` to change how many units the group shares. **Edit** corrects a name, purchased quantity or net total for the whole line. To keep five of six bottles, press `−` once. Changing the purchased quantity to five would instead distribute the full line total across five bottles. In a saved receipt, typing row numbers adds to the existing exclusions. Before you confirm, the bot warns you if a previously excluded item will become visible to others.
- **Manual entry:** Change the amount, comment or both. Tap **Save**, compare the old and new totals, then confirm. Cancelling or restarting discards only the draft.
- **Delete and restore:** A confirmed deletion removes the expense from balances but keeps a marked record in History. **Restore** brings it back. **Changes** shows the author, UTC time and amounts before and after each change. Reverting to an earlier version adds a new entry to the log.

New records preserve the original split, including who covered each guest. Revisions never redistribute an earlier purchase to new members. Older records lack the full split; where an equal split cannot be verified, the bot prorates the new amount using the original recorded shares. Currency stays locked while history contains any records, including temporarily deleted expenses.

SQLite keeps all saved receipt rows and previous versions, including excluded rows. Only the payer can access the full selection in the editor. Other participants see only included items and quantities. Editing does not call OpenAI. Rows and units omitted by older versions cannot be recovered.

### All receipts and permanent deletion

The organizer can select **History → All receipts** to browse receipts from everyone in the event, including temporarily deleted receipts but not manual entries. Private items stay hidden. The organizer cannot edit someone else's purchases.

The payer or organizer can open a receipt and select **Delete permanently**. Check the number, payer and amount before confirming. The bot removes the receipt, all items and all revisions from the event, recalculates balances and cannot restore the record. Other expense numbers stay the same. The bot keeps the number and a hash of the update key to reject duplicate Telegram updates. This does not erase earlier Telegram messages, backups or data held by external services.

## Receipt processing and privacy

- The bot looks for a QR code locally. A QR containing `{"currency":"EUR","totalSum":47550,"items":[{"name":"Bread","sum":12550},{"name":"Apples","sum":35000}]}` supplies line totals in integer minor units. The sum must match. This is a supported payload format, not a universal receipt QR standard. Unmarked itemized JSON is only used directly for legacy-compatible RUB events.
- There is one optional regional adapter. Russian fiscal QR codes contain identifiers and a total, not line items. Only set `PROVERKACHEKA_TOKEN` if you want to send those fiscal details to [proverkacheka.com](https://proverkacheka.com/uslugi-a9) for RUB receipts. Check its data and billing terms first. It receives no photos. No third-party fiscal provider is enabled by default. The bot does not open arbitrary QR links.
- If no usable item list is available, the original image goes to OpenAI with `store: false`. Remove sensitive information and location metadata before sending. The bot does not keep photos in SQLite. An explicit currency mismatch is not converted or saved. Check the currency and line items before confirming, especially for ambiguous currency symbols.
- The scanner accepts JPEG/PNG up to 10 MiB as photos or 20 MiB as files. Local QR decoding is skipped above 16 megapixels. At most 80 rows are supported. OpenAI gets at most three attempts per scan. Budget exhaustion stops retries immediately. You can always enter the expense manually.

## Storage and testing

[Backend architecture (in Russian)](internal/README.md) · [Mini App architecture and development (in Russian)](web/README.md).

SQLite lives in the `events` volume at `/data/events.db`. Stop the bot before backing up the whole `/data` directory, including any WAL files. Use `docker compose down` without `-v` to retain data. Dialogue state and unsaved drafts are lost on restart; reopen the event from `/events`. Chat updates run in order per user, so other users can continue while a receipt is being scanned. The Mini App may ask you to retry a conflicting request. For public access, plan API spending limits and abuse controls before sharing the bot widely.

`cmd/bot` delegates startup to `internal/bootstrap`. `internal/adapters/telegram/bot` wires chat and the Mini App, whose HTTP handlers live in `internal/adapters/telegram/miniapp/http`. Accounting rules live in `internal/domain`; shared operations live in `internal/application`. Its `Ledger` lets future clients work with events and expenses for verified internal accounts. There is no separate login or public API for those clients yet.

```sh
docker compose run --rm -T test
docker compose run --rm -T test go vet ./...
docker compose run --rm -T test gofmt -l cmd internal
docker compose -f compose.web.yaml run --rm -T ui sh -ec 'npm ci && npm test && npm run build'
```

Integration and import-boundary tests live in `internal/tests/{ledger,telegram,architecture}`. The test service uses temporary databases and local HTTP servers. It does not mount production data or receive bot credentials.