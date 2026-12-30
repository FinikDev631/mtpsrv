<p align="center">
  <img src="./mtpsrv-logo.png" alt="mtpsrv" width="128" height="128" />
</p>

<h1 align="center">mtpsrv</h1>

<p align="center">
  <strong>Self-hosted Telegram-совместимый MTProto-сервер (Go + TL Layer 237) с MD3 Purple админ-панелью, нативным пультом на Rust, подарками Star Gifts, адаптивными метками Major/Hold и полным Bot API.</strong>
</p>

---

## Что внутри

- **MTProto-сервер (`cmd/telesrv`):** TCP + WebSocket, чаты, супергруппы, каналы, звонки (SFU/TURN), реакции, стикеры, истории, звёзды (Telegram Stars), монетизация и вывод звёзд с каналов и ботов.
- **Уникальная MD3 Purple админ-панель (`cmd/telesrv-admin`):**
  - Двухуровневая навигация, `Ctrl+K` Command Palette, Bento-дашборд, панель быстрой выдачи (`⚡ Быстрая выдача`).
  - **Автогенерация пароля:** при первом запуске с пустым `TELESRV_ADMIN_UI_PASSWORD` / `TELESRV_ADMIN_SESSION_KEY` админка сама генерирует криптостойкий случайный пароль и ключи, сохраняет их в `.env` и выводит в консоль.
  - Прозрачные **адаптивные метки Major и Hold** (`text_color: true`) — вшиты прямо в бинарник, синие в обычных чатах и автоматически прозрачные под цвет NFT-обложки в профиле, с автовыбором встроенных ботов-верификаторов.
  - Массовый импорт официальных подарков (`giftfetch`) с выделением через `Shift+Click` / `Ctrl+Click` и публикацией пачкой.
  - **3-уровневая система спам-блока** (`@SpamBot` + `400 PEER_FLOOD`: уровень 1 — личка незнакомцам, уровень 2 — личка и публичные группы, уровень 3 — все чаты кроме Избранного и `@SpamBot`).
  - **Шкала рейтинга аккаунта** как в оригинальном Telegram (с поддержкой отрицательных уровней и мгновенного пересчёта).
  - **Расширенные системные рассылки** от `777000` (`@mtpsrv`): HTML-форматирование, 6 стилей шрифтов, прикрепление изображений и inline-кнопки со ссылками.
- **Улучшенный `@BotFather`:** выбор языка (Русский / English) по `/start`, интерактивное меню `/mybots`, вывод звёзд с ботов `/withdraw` с подтверждением.
- **Нативный пульт управления на Rust (`mtpsrv-app-rs`):** десктопное приложение на `eframe`/`egui` в стиле Material Design 3 Purple (без WebView) — запуск/остановка сервера и админки, живые логи с фильтрами, тесты, управление ключами `.env` и встроенная База знаний.
- **Локальный Bot API (190+ методов, порт `8081`):** совместим с `aiogram`, `python-telegram-bot`, `grammY`, `telethon`.

## Быстрый старт

### Требования

- Go 1.24+
- Node.js 20+ (для сборки фронтенда админ-панели)
- PostgreSQL 16/17 и Redis
- *(Опционально)* Rust / Cargo для сборки нативного пульта `mtpsrv-app-rs`

### Сборка из исходников

```powershell
# 1. Сборка веб-интерфейса админки
cd cmd\telesrv-admin\web
npm ci
npm run build
cd ..\..\..

# 2. Сборка сервера, админки и утилит
go build -o bin\mtpsrv.exe ./cmd/telesrv
go build -o bin\mtpsrv-admin.exe ./cmd/telesrv-admin
go build -o bin\mtpsrv-giftfetch.exe ./cmd/giftfetch
go build -o bin\mtpsrv-giftimport.exe ./cmd/giftimport
go build -o bin\mtpsrv-verifymark.exe ./cmd/verifymark

# 3. (Опционально) Сборка нативного Rust-пульта
cd mtpsrv-app-rs
cargo build --release
copy target\release\mtpsrv-app.exe ..\mtpsrv-app.exe
```

### Конфигурация и запуск

1. Поднимите PostgreSQL и Redis (например, `docker compose -f deploy/docker-compose.yml up -d`).
2. Скопируйте `.env.example` в `.env` и укажите `TELESRV_POSTGRES_DSN` / `TELESRV_REDIS_ADDR`.
   Поля `TELESRV_ADMIN_UI_PASSWORD`, `TELESRV_ADMIN_SESSION_KEY` и `TELESRV_ADMIN_API_TOKEN` можно оставить пустыми — при первом запуске `mtpsrv-admin` сгенерирует надёжные случайные значения автоматически и сохранит их в `.env`.
3. Запустите сервер `bin/mtpsrv` и админ-панель `bin/mtpsrv-admin` (откроется на `http://127.0.0.1:2600`).

### Импорт официальных подарков Telegram (`giftfetch`)

Данные и снапшоты подарков не хранятся в репозитории — их можно выгрузить из Telegram самостоятельно:

```powershell
.\bin\mtpsrv-giftfetch.exe -login-qr
.\bin\mtpsrv-giftfetch.exe -out data\official-gifts
```

После этого подарки появятся на странице **Подарки** в админ-панели (с поддержкой массового импорта и выбора через `Shift+Click`).

## Лицензия

См. файл [LICENSE](./LICENSE).
