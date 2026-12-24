#!/bin/sh
# Build lalu pasang ke server. Host dan domain dibaca dari deploy.env (lihat deploy.env.example).
set -eu
cd "$(dirname "$0")"
. ./deploy.env
host=${SSH_HOST:?isi SSH_HOST di deploy.env}
domain=${API_DOMAIN:?isi API_DOMAIN di deploy.env}
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o "$out/kasir-api" .
cp deploy/* "$out/"
remote=$(ssh "$host" mktemp -d)
scp -q "$out"/* "$host:$remote/"
ssh "$host" "sudo sh $remote/setup.sh $domain; status=\$?; rm -rf $remote; exit \$status"
