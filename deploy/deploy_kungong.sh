#!/usr/bin/env bash
set -euo pipefail

# OPC工作站 Web 平台 —— KUNGONG (ARM64 + 8×昇腾 910B4-1) 一键交叉编译与原子发布脚本
# 遵循 DirectorBoard 生产规范：本地编译 ARM64 Go 二进制 + 前端 Vite 静态包，全量同步资产与媒体侧车并软链零停机切换

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

SSH_KEY="${SSH_KEY:-$HOME/.ssh/id_ed25519_kungong}"
SSH_PORT="${SSH_PORT:-29080}"
SSH_HOST="${SSH_HOST:-root@47.103.55.200}"
REMOTE_BASE="${REMOTE_BASE:-/mnt/data/opc}"
RELEASE_TS="$(date +%Y%m%d_%H%M%S)"
SSH_OPTS=(-i "${SSH_KEY}" -p "${SSH_PORT}" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o IdentitiesOnly=yes)

echo "=== [1/7] 本地 Go ARM64 交叉编译 ==="
mkdir -p "${ROOT_DIR}/backend/bin"
(
  cd "${ROOT_DIR}/backend"
  go vet ./...
  CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o bin/opc-server ./cmd/opc-server
)
file "${ROOT_DIR}/backend/bin/opc-server" || true

echo "=== [2/7] 本地前端生产构建 ==="
(
  cd "${ROOT_DIR}/frontend"
  npm run build
)

echo "=== [3/7] 准备远端目录结构 (${REMOTE_BASE}) ==="
ssh "${SSH_OPTS[@]}" "${SSH_HOST}" "mkdir -p ${REMOTE_BASE}/{bin,migrations,frontend-releases/${RELEASE_TS},media-worker,storage,pgdata,redisdata,logs,backups,tmp,assets,output/{avatars,characters,outfits,poses,harvested,templates,voices}}"

echo "=== [4/7] 同步后端二进制、迁移、前端、媒体侧车、种子资产与公开媒体 ==="
RSYNC_SSH="ssh ${SSH_OPTS[*]}"
rsync -az -e "${RSYNC_SSH}" "${ROOT_DIR}/backend/bin/opc-server" "${SSH_HOST}:${REMOTE_BASE}/bin/opc-server.new"
rsync -az -e "${RSYNC_SSH}" "${ROOT_DIR}/backend/migrations/" "${SSH_HOST}:${REMOTE_BASE}/migrations/"
rsync -az --delete -e "${RSYNC_SSH}" "${ROOT_DIR}/frontend/dist/" "${SSH_HOST}:${REMOTE_BASE}/frontend-releases/${RELEASE_TS}/"
rsync -az --delete --exclude '__pycache__' --exclude '.pytest_cache' --exclude 'venv' --exclude '.venv' -e "${RSYNC_SSH}" "${ROOT_DIR}/media-worker/" "${SSH_HOST}:${REMOTE_BASE}/media-worker/"
rsync -az -e "${RSYNC_SSH}" "${ROOT_DIR}/deploy/docker-compose.remote.yml" "${SSH_HOST}:${REMOTE_BASE}/docker-compose.remote.yml"
rsync -az -e "${RSYNC_SSH}" "${ROOT_DIR}/deploy/.env.example" "${SSH_HOST}:${REMOTE_BASE}/.env.example"
rsync -az -e "${RSYNC_SSH}" "${ROOT_DIR}/deploy/opc-backend.service" "${SSH_HOST}:/etc/systemd/system/opc-backend.service"
rsync -az -e "${RSYNC_SSH}" "${ROOT_DIR}/deploy/opc-media.service" "${SSH_HOST}:/etc/systemd/system/opc-media.service"

if [ -d "${ROOT_DIR}/assets" ]; then
  rsync -az -e "${RSYNC_SSH}" "${ROOT_DIR}/assets/" "${SSH_HOST}:${REMOTE_BASE}/assets/"
fi
for pub_dir in avatars characters outfits poses harvested templates voices; do
  if [ -d "${ROOT_DIR}/output/${pub_dir}" ]; then
    rsync -az -e "${RSYNC_SSH}" "${ROOT_DIR}/output/${pub_dir}/" "${SSH_HOST}:${REMOTE_BASE}/output/${pub_dir}/"
  fi
done

echo "=== [5/7] 远端校验/生成脱敏 .env (0600) 与 media-venv ==="
ssh "${SSH_OPTS[@]}" "${SSH_HOST}" bash -s <<EOF
set -euo pipefail
cd "${REMOTE_BASE}"
if [ ! -f "${REMOTE_BASE}/.env" ]; then
  PG_PW="\$(openssl rand -hex 16)"
  RD_PW="\$(openssl rand -hex 16)"
  AES_KEY="\$(openssl rand -hex 32)"
  JWT_SEC="\$(openssl rand -hex 32)"
  SIGN_SEC="\$(openssl rand -hex 32)"
  MEDIA_TOK="\$(openssl rand -hex 24)"
  SRVOR_KEY=""
  if [ -f /mnt/data/srvor/webui/.env ]; then
    SRVOR_KEY="\$(grep -E '^WEBUI_ACCESS_KEY=' /mnt/data/srvor/webui/.env | head -n1 | cut -d= -f2- || true)"
  fi
  umask 077
  sed \
    -e "s|CHANGE_ME_STRONG_PG_PASS|\${PG_PW}|g" \
    -e "s|CHANGE_ME_STRONG_REDIS_PASS|\${RD_PW}|g" \
    -e "s|0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef|\${AES_KEY}|g" \
    -e "s|CHANGE_ME_AT_LEAST_32_CHARS_RANDOM_JWT_SECRET|\${JWT_SEC}|g" \
    -e "s|CHANGE_ME_AT_LEAST_32_CHARS_SIGNED_URL_SECRET|\${SIGN_SEC}|g" \
    -e "s|CHANGE_ME_INTERNAL_MEDIA_TOKEN|\${MEDIA_TOK}|g" \
    -e "s|^SRVOR_WEBUI_KEY=.*|SRVOR_WEBUI_KEY=\${SRVOR_KEY}|g" \
    "${REMOTE_BASE}/.env.example" > "${REMOTE_BASE}/.env"
  echo "SRVOR_API_KEYS_FILE=/mnt/data/srvor/webui/data/api_keys.json" >> "${REMOTE_BASE}/.env"
  echo "已安全初始化 ${REMOTE_BASE}/.env (权限 0600，密钥已脱敏隐匿)"
fi
chmod 600 "${REMOTE_BASE}/.env"
if [ ! -x "${REMOTE_BASE}/media-venv/bin/uvicorn" ]; then
  /root/miniconda3/bin/python3 -m venv "${REMOTE_BASE}/media-venv"
  "${REMOTE_BASE}/media-venv/bin/pip" install --no-cache-dir -r "${REMOTE_BASE}/media-worker/requirements.txt" | tail -n 20
fi
EOF

echo "=== [6/7] 远端拉起隔离 Postgres/Redis、适配 SELinux 并原子切换重启服务 ==="
ssh "${SSH_OPTS[@]}" "${SSH_HOST}" bash -s <<EOF
set -euo pipefail
cd "${REMOTE_BASE}"
if docker compose version >/dev/null 2>&1; then
  COMPOSE_CMD="docker compose"
elif command -v docker-compose >/dev/null 2>&1; then
  COMPOSE_CMD="docker-compose"
else
  echo "未找到 docker compose 或 docker-compose" >&2
  exit 1
fi
\${COMPOSE_CMD} -f docker-compose.remote.yml up -d
mv -f "${REMOTE_BASE}/bin/opc-server.new" "${REMOTE_BASE}/bin/opc-server"
chmod +x "${REMOTE_BASE}/bin/opc-server"
# 适配 openEuler SELinux Enforcing：显式标记二进制与 media-venv 可执行文件为 bin_t 防止 203/EXEC
if command -v chcon >/dev/null 2>&1; then
  chcon -t bin_t "${REMOTE_BASE}/bin/opc-server" || true
  chcon -R -t bin_t "${REMOTE_BASE}/media-venv/bin" || true
fi
ln -sfn "${REMOTE_BASE}/frontend-releases/${RELEASE_TS}" "${REMOTE_BASE}/frontend-dist"
systemctl daemon-reload
systemctl enable opc-media.service opc-backend.service
systemctl restart opc-media.service
sleep 2
systemctl restart opc-backend.service
EOF

echo "=== [7/7] 远端健康探活与公开静态媒体直通核验 ==="
ssh "${SSH_OPTS[@]}" "${SSH_HOST}" bash -s <<'EOF'
set -euo pipefail
for i in $(seq 1 15); do
  if curl -fsS http://127.0.0.1:29131/healthz >/dev/null \
    && curl -fsS http://127.0.0.1:29130/healthz >/dev/null \
    && curl -fsS http://127.0.0.1:29130/api/v1/public/bootstrap >/dev/null; then
    STATUS_IMG="$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:29130/output/avatars/avatar_01_beauty_host.png)"
    echo "OPC Media Worker (29131) & Go Backend (29130) 健康在线！静态主播图探活 HTTP ${STATUS_IMG}"
    exit 0
  fi
  sleep 1
done
echo "健康检查超时，请查看 /mnt/data/opc/logs/" >&2
exit 1
EOF
