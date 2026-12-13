#!/usr/bin/env bash
# 在仓库根目录生成可直接解压运行的 Linux amd64 发行包。
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:?Usage: scripts/package-linux.sh vX.Y.Z}
[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "版本号应为 vX.Y.Z" >&2; exit 1; }
name="folio-$version-linux-amd64"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/$name/web" dist
(cd server && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$work/$name/folio" .)
(cd web && npm run build)
cp -R web/dist "$work/$name/web/dist"
cp LICENSE README.md README.zh-CN.md DEPLOY.md .env.example "$work/$name/"
git rev-parse HEAD > "$work/$name/COMMIT"
COPYFILE_DISABLE=1 tar -czf "dist/$name.tar.gz" -C "$work" "$name"
(cd dist && shasum -a 256 "$name.tar.gz" > "$name.tar.gz.sha256")
