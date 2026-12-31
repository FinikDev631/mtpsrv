#!/usr/bin/env bash
# mtpsrv — Automatic VPS migration from gramsrv / telesrv -> mtpsrv (Layer 237)
# Creates a full timestamped backup (PostgreSQL dump + .env + RSA keys) on the VPS
# before migrating, preserves active user sessions & media, and verifies startup.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/FinikDev631/mtpsrv/main/scripts/migrate-from-gramsrv.sh | sudo bash
#
# Optional env overrides:
#   OLD_DIR=/opt/gramsrv          # Path to existing gramsrv/telesrv folder
#   MTPSRV_DIR=/opt/mtpsrv        # Target directory for mtpsrv
#   BACKUP_ROOT=/var/backups      # Where to store the full backup

set -euo pipefail

REPO_URL="${MTPSRV_REPO:-https://github.com/FinikDev631/mtpsrv.git}"
BRANCH="${MTPSRV_BRANCH:-main}"
INSTALL_DIR="${MTPSRV_DIR:-/opt/mtpsrv}"
BACKUP_ROOT="${BACKUP_ROOT:-/var/backups}"
GO_BOOTSTRAP_VER="${MTPSRV_GO_VERSION:-1.24.2}"
STAMP="$(date -u +%Y%m%d-%H%M%S)"
BACKUP_DIR="${BACKUP_ROOT}/mtpsrv-migration-${STAMP}"

PURPLE='\033[1;35m'
GREEN='\033[1;32m'
YELLOW='\033[1;33m'
RED='\033[1;31m'
CYAN='\033[1;36m'
NC='\033[0m'

log()  { echo -e "${PURPLE}[migrate]${NC} $*"; }
ok()   { echo -e "${GREEN}[  OK   ]${NC} $*"; }
warn() { echo -e "${YELLOW}[ WARN  ]${NC} $*"; }
err()  { echo -e "${RED}[ FAIL  ]${NC} $*" >&2; exit 1; }

if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
  err "Запустите миграцию от root (sudo bash)."
fi

ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
  x86_64|amd64)  GO_ARCH="amd64" ;;
  aarch64|arm64) GO_ARCH="arm64" ;;
  *) err "Неподдерживаемая архитектура: $ARCH_RAW" ;;
esac

echo -e "${PURPLE}"
cat <<'BANNER'
  __  __ _____ ____  ____  ______     __
 |  \/  |_   _|  _ \/ ___||  _ \ \   / /
 | |\/| | | | | |_) \___ \| |_) \ \ / /
 | |  | | | | |  __/ ___) |  _ < \ V /
 |_|  |_| |_| |_|   |____/|_| \_\ \_/   gramsrv -> mtpsrv VPS Migrator
BANNER
echo -e "${NC}"

# 1. Detect existing gramsrv / telesrv installation
detect_old_dir() {
  if [[ -n "${OLD_DIR:-}" && -d "${OLD_DIR}" ]]; then
    echo "${OLD_DIR}"
    return
  fi
  for svc in gramsrv telesrv gramsrv.service telesrv.service; do
    if systemctl show -p WorkingDirectory --value "$svc" >/dev/null 2>&1; then
      wd="$(systemctl show -p WorkingDirectory --value "$svc" 2>/dev/null || true)"
      if [[ -n "$wd" && -d "$wd" && -f "$wd/.env" ]]; then
        echo "$wd"
        return
      fi
    fi
  done
  for cand in /opt/gramsrv /opt/telesrv /root/gramsrv /root/telesrv /srv/gramsrv /srv/telesrv /home/*/gramsrv /home/*/telesrv; do
    if [[ -d "$cand" && -f "$cand/.env" ]]; then
      echo "$cand"
      return
    fi
  done
  echo ""
}

SRC_DIR="$(detect_old_dir)"
if [[ -z "${SRC_DIR}" ]]; then
  err "Не удалось автоматически найти папку gramsrv/telesrv с .env. Укажите путь вручную: OLD_DIR=/путь/к/gramsrv curl -fsSL ... | sudo -E bash"
fi
ok "Найден существующий сервер: ${SRC_DIR}"

# 2. Stop old services cleanly before backup
log "1/7 · Остановка старых сервисов gramsrv/telesrv..."
OLD_SERVICES=()
for svc in gramsrv gramsrv-admin telesrv telesrv-admin; do
  if systemctl is-active --quiet "${svc}.service" 2>/dev/null; then
    systemctl stop "${svc}.service"
    OLD_SERVICES+=("${svc}.service")
    ok "Остановлен ${svc}.service"
  fi
done

# 3. Full backup on VPS (PostgreSQL dump + .env + RSA keys)
log "2/7 · Создание полного бэкапа в ${BACKUP_DIR}..."
mkdir -p "${BACKUP_DIR}"
chmod 700 "${BACKUP_DIR}"

cp -a "${SRC_DIR}/.env" "${BACKUP_DIR}/.env"
for rsa in server_rsa.pem server_rsa.pub.pem; do
  if [[ -f "${SRC_DIR}/data/${rsa}" ]]; then
    cp -a "${SRC_DIR}/data/${rsa}" "${BACKUP_DIR}/${rsa}"
  fi
done

PG_DSN="$(grep -E '^TELESRV_POSTGRES_DSN=' "${SRC_DIR}/.env" | head -n1 | cut -d= -f2- | tr -d '"' | tr -d "'" || true)"
if [[ -n "${PG_DSN}" ]] && command -v pg_dump >/dev/null 2>&1; then
  log "Дамп PostgreSQL (pg_dump)..."
  if pg_dump --format=custom --no-owner --no-acl "${PG_DSN}" -f "${BACKUP_DIR}/postgres.dump"; then
    ok "Бэкап PostgreSQL сохранён: ${BACKUP_DIR}/postgres.dump ($(du -h "${BACKUP_DIR}/postgres.dump" | awk '{print $1}'))"
  else
    warn "pg_dump по DSN не сработал, пробую через пользователя postgres..."
    if su - postgres -c "pg_dump --format=custom telesrv_main" > "${BACKUP_DIR}/postgres.dump" 2>/dev/null; then
      ok "Бэкап PostgreSQL сохранён: ${BACKUP_DIR}/postgres.dump"
    else
      rm -f "${BACKUP_DIR}/postgres.dump"
      err "Не удалось сделать дамп PostgreSQL! Миграция остановлена ради безопасности данных."
    fi
  fi
else
  warn "TELESRV_POSTGRES_DSN не найден или pg_dump отсутствует — проверяю локальную БД telesrv_main..."
  if command -v pg_dump >/dev/null 2>&1 && su - postgres -c "pg_dump --format=custom telesrv_main" > "${BACKUP_DIR}/postgres.dump" 2>/dev/null; then
    ok "Бэкап PostgreSQL сохранён: ${BACKUP_DIR}/postgres.dump"
  else
    rm -f "${BACKUP_DIR}/postgres.dump"
    err "Не удалось создать бэкап БД! Убедитесь, что PostgreSQL запущен и pg_dump установлен."
  fi
fi

# 4. Ensure Go & git are installed
log "3/7 · Проверка Go toolchain и зависимостей..."
if command -v apt-get >/dev/null 2>&1; then
  export DEBIAN_FRONTEND=noninteractive
  apt-get install -y -qq git curl ca-certificates openssl tar rsync >/dev/null 2>&1 || true
fi
export PATH="/usr/local/go/bin:$PATH"
if ! command -v go >/dev/null 2>&1; then
  TARBALL="go${GO_BOOTSTRAP_VER}.linux-${GO_ARCH}.tar.gz"
  curl -fsSL "https://go.dev/dl/${TARBALL}" -o "/tmp/${TARBALL}"
  rm -rf /usr/local/go
  tar -C /usr/local -xzf "/tmp/${TARBALL}"
  rm -f "/tmp/${TARBALL}"
fi
export GOTOOLCHAIN=auto
ok "Go готов: $(go version)"

# 5. Clone/update mtpsrv
log "4/7 · Загрузка mtpsrv (Layer 237 + 151 подарок) в ${INSTALL_DIR}..."
if [[ -d "${INSTALL_DIR}/.git" ]]; then
  git -C "${INSTALL_DIR}" fetch origin "${BRANCH}" --quiet
  git -C "${INSTALL_DIR}" checkout "${BRANCH}" --quiet
  git -C "${INSTALL_DIR}" reset --hard "origin/${BRANCH}" --quiet
else
  mkdir -p "$(dirname "${INSTALL_DIR}")"
  git clone --depth 1 --branch "${BRANCH}" "${REPO_URL}" "${INSTALL_DIR}" --quiet
fi
ok "mtpsrv готов ($(git -C "${INSTALL_DIR}" rev-parse --short HEAD))"

# 6. Copy .env, RSA keys, and blobs (preserving all sessions and media)
log "5/7 · Перенос .env, RSA-ключей (сессии не слетят) и медиафайлов..."
mkdir -p "${INSTALL_DIR}/data" "${INSTALL_DIR}/bin"
cp -a "${BACKUP_DIR}/.env" "${INSTALL_DIR}/.env"

set_env_default() {
  local key="$1" val="$2"
  if ! grep -qE "^${key}=" "${INSTALL_DIR}/.env"; then
    echo "${key}=${val}" >> "${INSTALL_DIR}/.env"
  fi
}
upsert_env() {
  local key="$1" val="$2"
  if grep -qE "^${key}=" "${INSTALL_DIR}/.env"; then
    sed -i "s|^${key}=.*|${key}=${val}|" "${INSTALL_DIR}/.env"
  else
    echo "${key}=${val}" >> "${INSTALL_DIR}/.env"
  fi
}

upsert_env "TELESRV_OFFICIAL_NAME" "mtpsrv"
upsert_env "TELESRV_OFFICIAL_USERNAME" "mtpsrv"
set_env_default "TELESRV_ADMIN_UI_PASSWORD" "$(openssl rand -base64 24 | tr -dc 'A-Za-z0-9' | head -c 20)"
set_env_default "TELESRV_ADMIN_SESSION_KEY" "$(openssl rand -hex 32)"
set_env_default "TELESRV_ADMIN_API_TOKEN" "$(openssl rand -hex 32)"
chmod 600 "${INSTALL_DIR}/.env"

for rsa in server_rsa.pem server_rsa.pub.pem; do
  if [[ -f "${BACKUP_DIR}/${rsa}" ]]; then
    cp -a "${BACKUP_DIR}/${rsa}" "${INSTALL_DIR}/data/${rsa}"
  fi
done
ok "Ключи RSA и .env перенесены"

if [[ -d "${SRC_DIR}/data/blobs" && "${SRC_DIR}" != "${INSTALL_DIR}" ]]; then
  log "Перенос data/blobs..."
  mkdir -p "${INSTALL_DIR}/data/blobs"
  if command -v rsync >/dev/null 2>&1; then
    rsync -a "${SRC_DIR}/data/blobs/" "${INSTALL_DIR}/data/blobs/"
  else
    cp -a "${SRC_DIR}/data/blobs/." "${INSTALL_DIR}/data/blobs/"
  fi
  ok "Медиафайлы (data/blobs) перенесены"
fi

# 7. Build mtpsrv binaries
log "6/7 · Сборка бинарников mtpsrv..."
cd "${INSTALL_DIR}"
go build -o "${INSTALL_DIR}/bin/mtpsrv" ./cmd/telesrv
go build -o "${INSTALL_DIR}/bin/mtpsrv-admin" ./cmd/telesrv-admin
go build -o "${INSTALL_DIR}/bin/mtpsrv-verifymark" ./cmd/verifymark
go build -o "${INSTALL_DIR}/bin/mtpsrv-giftimport" ./cmd/giftimport
go build -o "${INSTALL_DIR}/bin/mtpsrv-giftfetch" ./cmd/giftfetch
ok "Бинарники собраны"

# 8. Install systemd services, run forward DB migrations, and verify health
log "7/7 · Запуск mtpsrv и проверка миграций базы данных..."
cat > /etc/systemd/system/mtpsrv.service <<EOF
[Unit]
Description=mtpsrv MTProto Server
After=network-online.target postgresql.service redis-server.service
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=${INSTALL_DIR}
EnvironmentFile=${INSTALL_DIR}/.env
ExecStart=${INSTALL_DIR}/bin/mtpsrv
Restart=always
RestartSec=3
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
EOF

cat > /etc/systemd/system/mtpsrv-admin.service <<EOF
[Unit]
Description=mtpsrv MD3 Purple Admin Panel
After=network-online.target postgresql.service mtpsrv.service
Wants=mtpsrv.service

[Service]
Type=simple
WorkingDirectory=${INSTALL_DIR}
EnvironmentFile=${INSTALL_DIR}/.env
ExecStart=${INSTALL_DIR}/bin/mtpsrv-admin
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable --now mtpsrv.service mtpsrv-admin.service
systemctl restart mtpsrv.service mtpsrv-admin.service

HEALTHY=0
for _ in $(seq 1 25); do
  if systemctl is-active --quiet mtpsrv.service && curl -fsS http://127.0.0.1:2401/healthz >/dev/null 2>&1; then
    HEALTHY=1
    break
  fi
  sleep 1
done

if [[ "${HEALTHY}" -ne 1 ]]; then
  warn "mtpsrv не прошёл проверку здоровья за 25 секунд! Останавливаю mtpsrv для безопасного отката..."
  systemctl stop mtpsrv.service mtpsrv-admin.service || true
  echo ""
  echo -e "${RED}Последние строки лога mtpsrv:${NC}"
  journalctl -u mtpsrv.service -n 25 --no-pager || true
  echo ""
  echo -e "${YELLOW}Ваш полный бэкап в безопасности:${NC} ${BACKUP_DIR}"
  echo "  Восстановить БД можно командой:"
  echo "    pg_restore --clean --if-exists --no-owner -d \"${PG_DSN}\" \"${BACKUP_DIR}/postgres.dump\""
  if [[ ${#OLD_SERVICES[@]} -gt 0 ]]; then
    echo "  И запустить обратно старые сервисы:"
    echo "    systemctl start ${OLD_SERVICES[*]}"
  fi
  exit 1
fi

for svc in "${OLD_SERVICES[@]}"; do
  systemctl disable "${svc}" >/dev/null 2>&1 || true
done

ADMIN_PASS="$(grep -E '^TELESRV_ADMIN_UI_PASSWORD=' "${INSTALL_DIR}/.env" | head -n1 | cut -d= -f2- || true)"
PUBLIC_IP="$(curl -4 -fsSL --max-time 4 https://api.ipify.org 2>/dev/null || hostname -I | awk '{print $1}')"

echo ""
echo -e "${GREEN}================================================================${NC}"
echo -e "${GREEN}  Миграция gramsrv -> mtpsrv (Layer 237) завершена успешно!${NC}"
echo -e "${GREEN}================================================================${NC}"
echo -e "  ${CYAN}Полный бэкап:${NC}    ${BACKUP_DIR}"
echo -e "  ${CYAN}Новая папка:${NC}     ${INSTALL_DIR}"
echo -e "  ${CYAN}Старая папка:${NC}    ${SRC_DIR} (оставлена нетронутой)"
echo -e "  ${CYAN}MTProto:${NC}         ${PUBLIC_IP}:2398 (старые клиенты и сессии сохранены)"
echo -e "  ${CYAN}Веб-админка:${NC}     http://${PUBLIC_IP}:2600 (логин: admin)"
if [[ -n "${ADMIN_PASS:-}" ]]; then
  echo -e "  ${CYAN}Пароль админки:${NC}  ${ADMIN_PASS}"
fi
echo ""
echo -e "  ${YELLOW}Чтобы дозалить 151 официальный подарок из data/official-gifts:${NC}"
echo "    ${INSTALL_DIR}/bin/mtpsrv-giftimport -dir ${INSTALL_DIR}/data/official-gifts -token \$(grep '^TELESRV_ADMIN_API_TOKEN=' ${INSTALL_DIR}/.env | cut -d= -f2-)"
echo -e "${GREEN}================================================================${NC}"
