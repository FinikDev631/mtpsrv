const I18N = {
  ru: {
    "nav.features": "Возможности",
    "nav.badges": "Метки Major & Hold",
    "nav.stack": "Архитектура",
    "nav.quickstart": "Быстрый старт",
    "hero.title": "Свой MTProto-сервер с MD3 админкой и пультом на Rust",
    "hero.lead": "Self-hosted Telegram-совместимый сервер для локальной разработки и приватных сетей: полные Star Gifts и NFT, адаптивные метки Major & Hold, 3-уровневый спам-блок, рейтинг, улучшенный BotFather и 190+ методов Bot API.",
    "hero.ctaGitHub": "Открыть на GitHub",
    "hero.ctaStart": "Собрать за 2 минуты",
    "stats.tl": "Слой MTProto",
    "stats.botapi": "Методов Bot API",
    "stats.webview": "WebView в пульте",
    "stats.autopw": "Крипто-пароль",
    "features.eyebrow": "ВОЗМОЖНОСТИ",
    "features.title": "Полный стек из коробки — без костылей и ручного SQL",
    "f1.t": "MD3 Purple админ-панель",
    "f1.d": "Двухуровневая навигация, быстрый поиск по Ctrl+K, Bento-дашборд, модалка быстрой выдачи, превью изменений БД перед подтверждением и автоматическая генерация случайного пароля при первом запуске.",
    "f2.t": "Нативный пульт на Rust (egui)",
    "f2.d": "Лёгкое десктопное приложение без WebView и Electron: управление процессами сервера и админки, живые логи с фильтрами, тесты, генератор ключей .env и встроенная база знаний.",
    "f3.t": "Официальные подарки и NFT",
    "f3.d": "Утилита giftfetch для выгрузки каталога из Telegram, массовый импорт пачкой с выделением через Shift+Click / Ctrl+Click, апгрейды в коллекционные NFT, перепродажа, офферы и аукционы.",
    "f4.t": "3-уровневый спам-блок и рейтинг",
    "f4.d": "Встроенный @SpamBot с PEER_FLOOD: 1 уровень (ЛС незнакомцам), 2 уровень (+ публичные группы), 3 уровень (все чаты кроме Избранного и @SpamBot). Шкала рейтинга аккаунта с минусовыми уровнями как в оригинале.",
    "f5.t": "Улучшенный @BotFather и вывод звёзд",
    "f5.d": "Выбор языка RU/EN прямо по /start, интерактивное меню /mybots, вывод звёзд с ботов командой /withdraw с подтверждением и исправленная монетизация каналов.",
    "f6.t": "Системные рассылки 777000",
    "f6.d": "Отправка сообщений от системного аккаунта @mtpsrv с HTML-разметкой, 6 стилями шрифтов, прикреплением картинок и конструктором inline-кнопок со ссылками.",
    "badges.eyebrow": "ВЕРИФИКАЦИЯ",
    "badges.title": "Адаптивные метки Major & Hold",
    "badges.desc": "Обе метки вшиты прямо в бинарник сервера с чисто-белой векторной маской (text_color: true) и автоматическим выбором бота-верификатора. Покликай фоны справа, чтобы увидеть, как они адаптируются под чат и NFT-профиль.",
    "bg.dark": "Чат (тёмный)",
    "bg.light": "Чат (светлый)",
    "stack.eyebrow": "АРХИТЕКТУРА",
    "stack.title": "Автономная работа без внешних доменов",
    "p.mtproto": "Клиенты Telegram (TCP / WS)",
    "p.admin": "MD3 Purple панель + авто-пароль",
    "p.api": "Loopback API управления и импорта",
    "p.bot": "190+ методов Bot API",
    "p.web": "Локальные ссылки и /healthz",
    "p.db": "PostgreSQL 16/17 и Redis",
    "qs.eyebrow": "БЫСТРЫЙ СТАРТ",
    "qs.title": "Сборка из исходников за пару минут",
    "qs.copy": "Копировать",
    "hint.chat": "Синий акцент в чатах",
    "hint.nft": "Прозрачная маска под NFT-фон",
    "toast.copied": "Команды скопированы в буфер"
  },
  en: {
    "nav.features": "Features",
    "nav.badges": "Major & Hold Badges",
    "nav.stack": "Architecture",
    "nav.quickstart": "Quick Start",
    "hero.title": "Self-hosted MTProto server with MD3 Admin & Rust launcher",
    "hero.lead": "Open-source Telegram-compatible MTProto server (Go, TL Layer 237) built for local testing and private deployments: Star Gifts & NFTs, adaptive Major & Hold badges, 3-tier SpamBlock, account rating, multilingual BotFather, and 190+ Bot API methods.",
    "hero.ctaGitHub": "View on GitHub",
    "hero.ctaStart": "Build in 2 minutes",
    "stats.tl": "MTProto Layer",
    "stats.botapi": "Bot API Methods",
    "stats.webview": "WebView Bloat",
    "stats.autopw": "Crypto Password",
    "features.eyebrow": "FEATURES",
    "features.title": "Complete self-hosted stack out of the box",
    "f1.t": "MD3 Purple Admin Panel",
    "f1.d": "Dual-tier navigation, Ctrl+K Command Palette, Bento dashboard, Quick Grant modal, DB payload preview before confirming actions, and automatic strong random password generation on first boot.",
    "f2.t": "Native Rust Control Center (egui)",
    "f2.d": "Fast native desktop app with zero WebView: process lifecycle management, live filtered logs, built-in self-tests, .env secret generator, and searchable Knowledge Base.",
    "f3.t": "Star Gifts & NFT Collectibles",
    "f3.d": "Includes giftfetch to mirror official Telegram gifts, Shift+Click / Ctrl+Click batch catalog publishing, NFT upgrades, resale listings, offers, and auctions.",
    "f4.t": "3-Level SpamBlock & Rating",
    "f4.d": "Built-in @SpamBot enforcing PEER_FLOOD across 3 strictness levels (strangers, public groups, full chat lock), plus Telegram-aligned positive and negative account rating levels.",
    "f5.t": "Enhanced @BotFather & Withdrawals",
    "f5.d": "RU/EN language picker on /start, inline /mybots dashboard, /withdraw bot Stars flow with confirmation, and working channel Stars monetization.",
    "f6.t": "Rich System Broadcasts (777000)",
    "f6.d": "Send formatted announcements from @mtpsrv with HTML styling, 6 font transforms, image attachments, and inline URL button builders.",
    "badges.eyebrow": "VERIFICATION",
    "badges.title": "Adaptive Major & Hold Badges",
    "badges.desc": "Both verification badges are embedded into the binary with pure-white adaptive masks (text_color: true) and auto-seeded verifier bots. Switch backdrops on the right to preview chat vs. NFT profile rendering.",
    "bg.dark": "Chat (Dark)",
    "bg.light": "Chat (Light)",
    "stack.eyebrow": "ARCHITECTURE",
    "stack.title": "Runs autonomously with zero external domain required",
    "p.mtproto": "Telegram Clients (TCP / WS)",
    "p.admin": "MD3 Purple Web UI + Auto-PW",
    "p.api": "Loopback Control & Import API",
    "p.bot": "190+ Bot API Methods",
    "p.web": "Local Links & /healthz",
    "p.db": "PostgreSQL 16/17 & Redis",
    "qs.eyebrow": "QUICK START",
    "qs.title": "Build from source in minutes",
    "qs.copy": "Copy",
    "hint.chat": "Classic blue accent in chats",
    "hint.nft": "Adaptive translucent NFT tint",
    "toast.copied": "Commands copied to clipboard"
  }
};

const CONSOLE_VIEWS = {
  stack: `
    <div class="svc-row"><div><strong>MTProto Core</strong><small>TCP + WebSocket · DC 2</small></div><code>:2398</code><span class="status-pill ok">ONLINE</span></div>
    <div class="svc-row"><div><strong>MD3 Purple Admin</strong><small>Auto-generated 20-char password</small></div><code>:2600</code><span class="status-pill purple">AUTO-PW</span></div>
    <div class="svc-row"><div><strong>Local Bot API Gateway</strong><small>aiogram · telethon · grammY</small></div><code>:8081</code><span class="status-pill ok">190+ API</span></div>
    <div class="svc-row"><div><strong>Major & Hold Verifiers</strong><small>Embedded adaptive .tgs masks</small></div><code>text_color</code><span class="status-pill blue">ADAPTIVE</span></div>
    <div class="svc-row"><div><strong>@SpamBot + Account Rating</strong><small>3 PEER_FLOOD tiers · Telegram scale</small></div><code>L-10..100</code><span class="status-pill rose">ACTIVE</span></div>
  `,
  admin: `
    <div class="svc-row"><div><strong>Auto-Generated Password</strong><small>Saved to .env & printed on first launch</small></div><code>crypto/rand</code><span class="status-pill ok">SECURE</span></div>
    <div class="svc-row"><div><strong>Command Palette & Quick Grant</strong><small>Stars · Premium · SpamBlock · Rating</small></div><code>Ctrl + K</code><span class="status-pill purple">1-CLICK</span></div>
    <div class="svc-row"><div><strong>Batch Gift Publisher</strong><small>Shift+Click & Ctrl+Click selection</small></div><code>giftfetch</code><span class="status-pill blue">BATCH</span></div>
    <div class="svc-row"><div><strong>Rich 777000 Broadcasts</strong><small>HTML · 6 fonts · Photos · URL buttons</small></div><code>@mtpsrv</code><span class="status-pill rose">MEDIA</span></div>
  `,
  botapi: `
    <div class="svc-row"><div><strong>Verification Endpoints</strong><small>verifyUser · verifyChat · removeVerification</small></div><code>/bot&lt;T&gt;/</code><span class="status-pill blue">NATIVE</span></div>
    <div class="svc-row"><div><strong>@BotFather Multilingual</strong><small>/start RU/EN · /mybots · /withdraw</small></div><code>Stars</code><span class="status-pill ok">READY</span></div>
    <div class="svc-row"><div><strong>Stickers, Gifts & Invites</strong><small>getUserGifts · createChatInviteLink</small></div><code>190+</code><span class="status-pill purple">COMPAT</span></div>
    <div class="svc-row"><div><strong>Channel Stars Monetization</strong><small>Revenue view & withdrawal enabled</small></div><code>Payments</code><span class="status-pill rose">FIXED</span></div>
  `
};

const CODE_SNIPPETS = {
  build: `git clone https://github.com/FinikDev631/mtpsrv.git
cd mtpsrv

# 1. Build MD3 Purple Admin Web UI
cd cmd/telesrv-admin/web && npm ci && npm run build && cd ../../..

# 2. Build MTProto server & admin panel
go build -o bin/mtpsrv ./cmd/telesrv
go build -o bin/mtpsrv-admin ./cmd/telesrv-admin

# 3. Start Postgres + Redis and launch
cp .env.example .env
./bin/mtpsrv
./bin/mtpsrv-admin   # auto-generates strong admin password into .env`,
  rust: `cd mtpsrv-app-rs
cargo build --release

# Launch native MD3 Purple Control Center (zero WebView)
./target/release/mtpsrv-app`,
  gifts: `# Build giftfetch & mirror official Telegram Star Gifts locally
go build -o bin/mtpsrv-giftfetch ./cmd/giftfetch
./bin/mtpsrv-giftfetch -login-qr
./bin/mtpsrv-giftfetch -out data/official-gifts

# Then open Admin UI -> Gifts and Shift+Click to publish in bulk`
};

let lang = "ru";
let activeBg = "chat-dark";

function applyLang() {
  const dict = I18N[lang];
  document.documentElement.lang = lang;
  document.getElementById("langToggle").textContent = lang === "ru" ? "EN" : "RU";
  document.querySelectorAll("[data-i18n]").forEach((el) => {
    const key = el.getAttribute("data-i18n");
    if (dict[key]) el.textContent = dict[key];
  });
  updateBadgeHint();
}

function updateBadgeHint() {
  const dict = I18N[lang];
  const isNft = activeBg.startsWith("nft-");
  const txt = isNft ? dict["hint.nft"] : dict["hint.chat"];
  document.getElementById("badgeModeHint").textContent = txt;
  document.getElementById("badgeModeHint2").textContent = txt;
}

document.getElementById("langToggle").addEventListener("click", () => {
  lang = lang === "ru" ? "en" : "ru";
  applyLang();
});

document.querySelectorAll(".ctab").forEach((btn) => {
  btn.addEventListener("click", () => {
    document.querySelectorAll(".ctab").forEach((b) => b.classList.remove("active"));
    btn.classList.add("active");
    document.getElementById("consoleBody").innerHTML = CONSOLE_VIEWS[btn.dataset.ctab];
  });
});

document.querySelectorAll(".sw-btn").forEach((btn) => {
  btn.addEventListener("click", () => {
    document.querySelectorAll(".sw-btn").forEach((b) => b.classList.remove("active"));
    btn.classList.add("active");
    activeBg = btn.dataset.bg;
    const stage = document.getElementById("badgeStage");
    stage.className = "badges-stage bg-" + activeBg;
    updateBadgeHint();
  });
});

document.querySelectorAll(".qtab").forEach((btn) => {
  btn.addEventListener("click", () => {
    document.querySelectorAll(".qtab").forEach((b) => b.classList.remove("active"));
    btn.classList.add("active");
    document.getElementById("codeBlock").textContent = CODE_SNIPPETS[btn.dataset.qtab];
  });
});

document.getElementById("copyCodeBtn").addEventListener("click", async () => {
  const text = document.getElementById("codeBlock").textContent;
  try {
    await navigator.clipboard.writeText(text);
    const toast = document.getElementById("toast");
    toast.textContent = I18N[lang]["toast.copied"];
    toast.classList.add("show");
    setTimeout(() => toast.classList.remove("show"), 2000);
  } catch {}
});
