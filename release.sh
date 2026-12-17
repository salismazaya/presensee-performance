#!/usr/bin/env bash
set -euo pipefail

# Bundle database rilis: dist frontend, binary Go, .env, dan folder persistance.
# Pemakaian: ./release.sh [versi]
#   SKIP_FRONTEND=1 ./release.sh   # pakai frontend/dist yang sudah ada
#   GOOS=windows ./release.sh      # target Windows
#   GOARCH=arm64 ./release.sh      # target arsitektur lain

ROOT=$(cd "$(dirname "$0")" && pwd)
cd "$ROOT"

VERSION=${1:-${VERSION:-$(tr -d '[:space:]' < .version)}}
GOOS=${GOOS:-linux}
GOARCH=${GOARCH:-amd64}
NAME="presensee-performance-${VERSION}-${GOOS}-${GOARCH}"
OUT_DIR="$ROOT/release"
STAGE="$OUT_DIR/$NAME"
ZIP="$OUT_DIR/$NAME.zip"

need() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "butuh '$1' di PATH" >&2
    exit 1
  }
}

need go
need zip

if [ "${SKIP_FRONTEND:-0}" != "1" ]; then
  need bun
  (cd frontend && bun install --frozen-lockfile && bun run build)
fi

if [ ! -f frontend/dist/index.html ]; then
  echo "frontend/dist belum ada; jalankan tanpa SKIP_FRONTEND=1" >&2
  exit 1
fi

# Nama binary dan path di .env mengikuti OS target.
if [ "$GOOS" = "windows" ]; then
  BIN_NAME="presensee.exe"
  DB_PATH='.\persistance\presensee.db'
  MEDIA_PATH='.\persistance\media'
  FILES_PATH='.\var\files'
  DIST_PATH='.\dist'
else
  BIN_NAME="presensee"
  DB_PATH='./persistance/presensee.db'
  MEDIA_PATH='./persistance/media'
  FILES_PATH='./var/files'
  DIST_PATH='./dist'
fi

rm -rf "$STAGE"
mkdir -p "$STAGE/persistance/media"

cp -R frontend/dist "$STAGE/dist"

echo "build binary ${GOOS}/${GOARCH}..."
CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" \
  go build -trimpath -ldflags="-s -w" -o "$STAGE/$BIN_NAME" ./cmd/server
if [ "$GOOS" != "windows" ]; then
  chmod +x "$STAGE/$BIN_NAME"
fi

cp .version "$STAGE/.version"

cat > "$STAGE/.env" <<EOF
VERSION=${VERSION}
DEBUG=False
PORT=8000
DATABASE_PATH=${DB_PATH}
MEDIA_DIR=${MEDIA_PATH}
FILE_STORE_DIR=${FILES_PATH}
FRONTEND_DIST=${DIST_PATH}
BASE_URL=http://127.0.0.1:8000
ALLOWED_HOSTS=127.0.0.1,localhost
TIME_ZONE=Asia/Jakarta
SERVE_MEDIA=True
EOF

echo "siapkan database awal..."
HOST_GOOS=$(go env GOHOSTOS)
HOST_GOARCH=$(go env GOHOSTARCH)
GOOS="$HOST_GOOS" GOARCH="$HOST_GOARCH" DATABASE_PATH="$STAGE/persistance/presensee.db" go run ./cmd/migrate up

rm -f "$ZIP"
(cd "$OUT_DIR" && zip -qr "$NAME.zip" "$NAME")

echo
echo "rilis: $ZIP"
(cd "$OUT_DIR" && unzip -l "$NAME.zip" | sed -n '1,20p')
