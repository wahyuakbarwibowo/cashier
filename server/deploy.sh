#!/bin/sh
# Build lalu pasang ke server. Pemakaian: ./deploy.sh [host-ssh]
set -eu
cd "$(dirname "$0")"
host=${1:-my-server}
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o "$out/kasir-api" .
cp deploy/* "$out/"
remote=$(ssh "$host" mktemp -d)
scp -q "$out"/* "$host:$remote/"
ssh "$host" "sudo sh $remote/setup.sh; status=\$?; rm -rf $remote; exit \$status"
