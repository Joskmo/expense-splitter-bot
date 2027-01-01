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

Open the bot shown in the logs and send `/start`. Run one polling instance per bot token, with no webhook. No inbound port is required. If the default subnet overlaps another network, set `BOT_SUBNET` to an unused subnet.

## Private access

Before starting, set `TG_ADMIN_ID` in `.env` to the sole administrator’s numeric Telegram user ID, not a handle or group ID. The bot refuses to start without a valid ID. **Only the administrator has access by default**, including on upgrade. Back up the data volume before upgrading: SQLite migrates automatically to schema version 2. Existing events and expenses remain intact, but previous participants need access too.

Open `/admin` in a private chat or use the administrator button in `/menu`:

- **Personal link** binds the invitation to a Telegram ID. Prefer this if a link might be forwarded. A friend can send `/start` to see their own ID.
- **Invite** issues a link for the first eligible new user to open it and press Start. Share privately. Both kinds expire after seven days, work once and can be revoked while pending. Only a hash is stored; keep the original message or issue a replacement.
- **Add by ID** grants access directly after confirmation. Use **Users** to block or restore access. A new invitation cannot override a block. Blocking does not remove someone from events or change their debts.

Bot access and event invitations are independent. Grant bot access first, then share a separate event link. A friend who opened the event link first can open it again after admission. The bot administrator does not gain access to other people’s events.

## Getting around

`/menu` shows up to three recent events. `/events` lists all of them. Tap one to see group spending, what you paid, your share and what you owe or should get back. Your own transfers appear first. History starts with the latest expenses. Most taps update the same message; invitation links stay in the chat. Open Participants and select a name for member actions. Event settings control currency and invite expiry, while `/settings` changes your personal language.

## Split a trip

1. Create a new event. The initial currency comes from the region in the organizer’s Telegram language tag, or the likely region for that language. The fallback is USD. Check the currency displayed on the event screen: the owner can change it with a three-letter ISO 4217 code **before the first expense**. Changing the interface language does not change the currency. Older events with no currency field retain RUB.
2. Invite each friend by name. Send their one-time link privately. The first eligible user to redeem it takes that seat. New links last seven days by default, configurable from 1 to 365 days. Reissuing a link invalidates the previous one. Invited friends count in splits immediately, even before joining. Expiration does not remove a seat.
3. For a guest without Telegram, select the person responsible for their share. For example, if you pay `90 dinner` in a EUR event with one friend and their guest, the friend owes you 60 EUR. Removing a payer also removes their guests from future splits. Past shares are never recalculated.
4. Enter what you paid as an amount and a required comment. You can also send the amount first, edit it and then send the comment. Both `.` and `,` mean a decimal separator, never a thousands separator. Precision follows the currency: `1200 taxi` for JPY, `12.50 lunch` for USD, `4.275 coffee` for KWD. Amounts are stored in integer minor units. Leftover units go to the earliest active seats in join-list order.
5. Alternatively, send the receipt, preferably as an uncompressed file. Each page shows five items with a running total for the whole receipt. Confirm to save or use `/cancel` to discard.
   - To share five of six bottles, tap `−` on the water row. At 69.99 each, the group pays 349.95 instead of 419.94. Tap `+` to add one back. The bot prorates the discounted line total and rounds once to the currency’s smallest unit.
   - Tap an item to exclude or restore the entire line. You can also send row numbers to exclude, e.g. `2, 4`; `0` restores everything.
   - To correct a misread name or purchase quantity, tap **Edit**, choose an item on the current page and select the field to correct. Correcting the purchase quantity keeps the original line total. Fractional weights count as a single line.
6. Check expense history and balances to see who should pay whom.

Use `/settings` to choose English, Russian or automatic language selection. The automatic setting selects Russian for `ru` and English otherwise.

## Receipt processing and privacy

- The bot looks for a QR code locally. A QR containing `{"currency":"EUR","totalSum":47550,"items":[{"name":"Bread","sum":12550},{"name":"Apples","sum":35000}]}` supplies line totals in integer minor units. The sum must match. This is a supported payload format, not a universal receipt QR standard. Unmarked itemized JSON is only used directly for legacy-compatible RUB events.
- There is one optional regional adapter. Russian fiscal QR codes contain identifiers and a total, not line items. Only set `PROVERKACHEKA_TOKEN` if you want to send those fiscal details to [proverkacheka.com](https://proverkacheka.com/uslugi-a9) for RUB receipts. Check its data and billing terms first. It receives no photos. No third-party fiscal provider is enabled by default. The bot does not open arbitrary QR links.
- If no usable item list is available, the original image goes to OpenAI with `store: false`. Remove sensitive information and location metadata before sending. The bot does not keep photos in SQLite. An explicit currency mismatch is not converted or saved. Check the currency and line items before confirming, especially for ambiguous currency symbols.
- The scanner accepts JPEG/PNG up to 10 MiB as photos or 20 MiB as files. Local QR decoding is skipped above 16 megapixels. At most 80 rows are supported. OpenAI gets at most three attempts per scan. Budget exhaustion stops retries immediately. You can always enter the expense manually.

## Storage and testing

SQLite lives in the `events` volume at `/data/events.db`. Stop the bot before backing up the whole `/data` directory, including any WAL files. Use `docker compose down` without `-v` to retain data. Unconfirmed drafts are in memory. Scans are sequential, so a long scan can delay other users. For public access, plan API spending limits and abuse controls before sharing the bot widely.

```sh
docker compose run --rm -T test
docker compose run --rm -T test go vet ./...
docker compose run --rm -T test gofmt -l cmd internal
```

The test service uses temporary databases and local HTTP servers. It does not mount production data or receive bot credentials. `internal/domain` implements the accounting rules; `internal/app` owns the dialogue and storage interfaces. `internal/sqlite`, `internal/telegram`, `internal/receipt`, `internal/fiscal` and `internal/vision` provide adapters and receipt routing. `cmd/bot` wires them together.
