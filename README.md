<p align="center">
  <img src="./assets/hero-banner.png" alt="mtpsrv — Self-hosted Telegram MTProto Server" width="100%" />
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26-4F378B?style=for-the-badge&logo=go&logoColor=EADDFF" alt="Go 1.26" />
  <img src="https://img.shields.io/badge/Rust-egui%20Native-4F378B?style=for-the-badge&logo=rust&logoColor=EADDFF" alt="Rust Control Center" />
  <img src="https://img.shields.io/badge/MTProto-TL%20Layer%20237-6750A4?style=for-the-badge&logo=telegram&logoColor=EADDFF" alt="TL Layer 237" />
  <img src="https://img.shields.io/badge/Bot%20API-190%2B%20Methods-381E72?style=for-the-badge&logo=probot&logoColor=EADDFF" alt="Bot API 190+" />
  <img src="https://img.shields.io/badge/UI-MD3%20Purple-7F67BE?style=for-the-badge&logo=materialdesign&logoColor=FFFFFF" alt="MD3 Purple" />
  <a href="./LICENSE"><img src="https://img.shields.io/badge/License-MIT-2D283E?style=for-the-badge" alt="License" /></a>
</p>

<p align="center">
  <a href="#возможности"><strong>Возможности</strong></a> ·
  <a href="#адаптивные-метки-major--hold"><strong>Метки Major & Hold</strong></a> ·
  <a href="#архитектура"><strong>Архитектура</strong></a> ·
  <a href="#быстрый-старт"><strong>Быстрый старт</strong></a> ·
  <a href="#подарки-star-gifts-giftfetch"><strong>Star Gifts</strong></a>
</p>

---

## Возможности

<p align="center">
  <img src="./assets/features-banner.png" alt="mtpsrv — Ключевые модули" width="100%" />
</p>

| Компонент | Порт по умолчанию | Описание |
| --- | :---: | --- |
| **MTProto Сервер** (`cmd/telesrv`) | `:2398` | TCP + WebSocket, чаты, супергруппы, каналы, звонки (SFU/TURN), истории, реакции, стикеры, Telegram Stars и монетизация каналов |
| **MD3 Purple Админка** (`cmd/telesrv-admin`) | `:2600` | Двухуровневая шапка, `Ctrl+K` Command Palette, Bento-дашборд, `⚡ Быстрая выдача`, 1-клик подтверждение с превью изменений в БД, **автогенерация случайного пароля** |
| **Admin REST API** | `:2599` | Внутренний loopback API для админ-действий, массового импорта подарков и управления верификациями |
| **Локальный Bot API** | `:8081` | 190+ методов Bot API (`aiogram`, `python-telegram-bot`, `grammY`, `telethon`), верификации, стикерпаки, инвайты, подарки |
| **Public Web / Healthz** | `:2401` | Локальные ссылки, health-check и веб-эндпоинты без необходимости привязывать внешний домен |
| **Нативный пульт на Rust** (`mtpsrv-app-rs`) | Desktop | Десктопный лаунчер на `eframe`/`egui` в стиле MD3 Purple без WebView: запуск/остановка стека, логи, тесты, генерация ключей `.env` и База знаний |

---

## Адаптивные метки Major & Hold

<p align="center">
  <img src="./assets/badges-showcase.png" alt="Адаптивные прозрачные метки Major и Hold" width="100%" />
</p>

- Обе метки (**Major** и **Hold**) вшиты прямо в бинарник (`internal/seed/badges`) и автоматически сидятся при первом старте вместе со встроенными ботами-верификаторами — **никакого ручного SQL и ручного выбора бота**.
- Используется чисто-белая векторная маска с флагом `text_color: true` и вырезом по правилу Even-Odd:
  - в обычных чатах и профилях клиент красит метку в **классический синий Telegram**;
  - на профилях с **NFT-обложкой коллекционного подарка** метка автоматически становится **прозрачной в тон обложке**.

---

## Архитектура

```mermaid
flowchart LR
    Client["MTProto Client<br/>(Desktop / Mobile / Web)"] -->|TCP / WS :2398| Server["mtpsrv<br/>(Go · TL Layer 237)"]
    Bots["Telegram Bots<br/>(aiogram / telethon / grammY)"] -->|HTTP :8081| Server
    AdminUI["MD3 Purple Admin<br/>(React · :2600)"] -->|REST :2599| Server
    RustApp["mtpsrv-app<br/>(Native Rust egui)"] -. управление и логи .-> Server
    RustApp -. управление и логи .-> AdminUI
    Server --> PG[("PostgreSQL 16/17")]
    Server --> Redis[("Redis")]
    AdminUI --> PG
```

---

## Что улучшено и добавлено

- **Автогенерация пароля и ключей:** если `TELESRV_ADMIN_UI_PASSWORD`, `TELESRV_ADMIN_SESSION_KEY` или `TELESRV_ADMIN_API_TOKEN` пустые, `mtpsrv-admin` при первом запуске сам генерирует криптостойкий 20-символьный пароль и 32-байтные ключи, сохраняет их в `.env` и выводит пароль в консоль (никаких слабых дефолтов вроде `admin`).
- **3-уровневый спам-блок (`@SpamBot` + `400 PEER_FLOOD`):**
  1. **Уровень 1** — запрет писать первым незнакомцам в ЛС;
  2. **Уровень 2** — запрет на ЛС незнакомцам и публичные группы;
  3. **Уровень 3** — полная блокировка отправки во все чаты, кроме Избранного и `@SpamBot`.
- **Рейтинг аккаунта как в оригинальном Telegram:** реальная прогрессия уровней от 0 до 100, поддержка отрицательных уровней (`-1`, `-2`, ...), мгновенный пересчёт по звёздам.
- **Улучшенный `@BotFather` и монетизация:** выбор языка (`Русский` / `English`) по `/start`, удобное меню `/mybots`, вывод звёзд с ботов командой `/withdraw` с подтверждением, исправленный вывод звёзд с каналов.
- **Расширенные системные рассылки (`777000` / `@mtpsrv`):** HTML-форматирование, 6 стилей шрифтов, загрузка изображений и конструктор inline-кнопок со ссылками.

---

## Быстрый старт

### Автоустановка на VPS в 1 команду (Ubuntu / Debian)

Установщик сам поставит PostgreSQL, Redis, Go, склонирует репозиторий в `/opt/mtpsrv`, сгенерирует криптостойкий пароль и ключи `.env`, соберёт бинарники, поднимет `systemd`-сервисы (`mtpsrv` и `mtpsrv-admin`), откроет порты UFW, **автоматически импортирует все 151 официальный подарок (124 NFT-сета) из `data/official-gifts`** и выведет готовый адрес админки + публичный RSA-ключ:

```bash
curl -fsSL https://raw.githubusercontent.com/FinikDev631/mtpsrv/main/scripts/install-vps.sh | sudo bash
```

> Повторный запуск этой же команды безопасно обновит сервер до последнего коммита без потери `.env` и базы данных.
> Все **151 официальных подарков (124 NFT-сета)** уже лежат прямо в `data/official-gifts/` — локально их можно загрузить в 1 клик через админку (`Подарки → Импорт`) или командой `./bin/mtpsrv-giftimport -dir data/official-gifts -token <TELESRV_ADMIN_API_TOKEN>`.

### Миграция с существующего VPS на `gramsrv` / `telesrv` (с авто-бэкапом)

Скрипт сам найдёт установленный `gramsrv` / `telesrv`, сделает **полный бэкап PostgreSQL (`pg_dump`), `.env` и RSA-ключей** в `/var/backups/mtpsrv-migration-...`, перенесёт `server_rsa.pem` и `data/blobs/` (чтобы **у пользователей не слетели сессии и медиа**), накатит SQL-миграции до `Layer 237` и проверит запуск (при ошибке — остановит миграцию и покажет команду отката):

```bash
curl -fsSL https://raw.githubusercontent.com/FinikDev631/mtpsrv/main/scripts/migrate-from-gramsrv.sh | sudo bash
```

### Требования (ручная сборка)

- **Go 1.24+** и **Node.js 20+**
- **PostgreSQL 16/17** и **Redis**
- *(Опционально)* **Rust / Cargo** для сборки нативного десктопного пульта `mtpsrv-app-rs`

<details open>
<summary><strong>1. Сборка сервера, админки и утилит (Windows / PowerShell)</strong></summary>

```powershell
# Сборка фронтенда MD3 Purple админ-панели
cd cmd\telesrv-admin\web
npm ci
npm run build
cd ..\..\..

# Сборка Go-бинарников
go build -o bin\mtpsrv.exe ./cmd/telesrv
go build -o bin\mtpsrv-admin.exe ./cmd/telesrv-admin
go build -o bin\mtpsrv-giftfetch.exe ./cmd/giftfetch
go build -o bin\mtpsrv-giftimport.exe ./cmd/giftimport
go build -o bin\mtpsrv-verifymark.exe ./cmd/verifymark
```

</details>

<details>
<summary><strong>2. Сборка нативного Rust-пульта (опционально)</strong></summary>

```powershell
cd mtpsrv-app-rs
cargo build --release
copy target\release\mtpsrv-app.exe ..\mtpsrv-app.exe
```

</details>

<details>
<summary><strong>3. Запуск PostgreSQL + Redis и первый старт</strong></summary>

```powershell
# Поднять БД через Docker (или использовать локальный PostgreSQL/Redis)
docker compose -f deploy\docker-compose.yml up -d

# Скопировать шаблон конфигурации
copy .env.example .env
# Укажите TELESRV_POSTGRES_DSN и TELESRV_REDIS_ADDR;
# пароль админки и ключи можно оставить пустыми — сгенерируются автоматически.

# Запуск сервера и админ-панели (http://127.0.0.1:2600)
.\bin\mtpsrv.exe
.\bin\mtpsrv-admin.exe
```

</details>

---

## Redis readiness (Windows development)

Native Windows development uses `TELESRV_REDIS_ADDR=127.0.0.1:6399` and the installed Memurai service. The Rust control center checks the exact configured endpoint with Redis PING (and AUTH if configured). If the local native endpoint is unavailable, it requests a normal service start, waits for readiness, and displays a diagnostic instead of launching a server that immediately exits. It never silently connects to another Redis instance or initializes a fresh cache.

If Memurai is stuck in START_PENDING or Windows denies service access, open Services (`services.msc`) with administrator rights and repair/restart that service. Check `memurai-cli -h 127.0.0.1 -p 6399 PING` before retrying. Do not delete the Redis data directory.

For the development Docker Compose dependencies, PostgreSQL is published on host port 15432 and Redis on host port 16379. When using that stack, explicitly configure the corresponding PostgreSQL DSN and `TELESRV_REDIS_ADDR=127.0.0.1:16379` in your local .env; a running container at 16379 does not make Redis at 6399 ready.

## Подарки Star Gifts (`giftfetch`)

Репозиторий не содержит тяжёлых дампов БД и архивов подарков. Вы можете выгрузить актуальный каталог официальных подарков напрямую из Telegram и загрузить его через админку (поддерживается выбор через `Shift+Click` / `Ctrl+Click` и массовый импорт пачкой):

```powershell
.\bin\mtpsrv-giftfetch.exe -login-qr
.\bin\mtpsrv-giftfetch.exe -out data\official-gifts
```

---

<p align="center">
  <img src="./mtpsrv-logo.png" alt="mtpsrv" width="44" height="44" />
  <br />
  <sub><strong>mtpsrv</strong> · Собрано на Go, Rust и Material Design 3 · <a href="./LICENSE">MIT License</a></sub>
</p>
