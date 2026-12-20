#!/usr/bin/env bash
set -euo pipefail
umask 077
app=$(cd "$(dirname "$0")/../.." && pwd -P)
root=$(dirname "$app")
sdk=$root/IAPro-SDK
branch=integration/overnight-linux
cd "$app"
[[ $(uname -sm) == 'Linux x86_64' && $EUID != 0 ]] || { echo 'Use Linux x86_64 como usuário comum.'; exit 1; }
[[ $(git branch --show-current) == "$branch" && -z $(git status --porcelain) ]] || { echo 'Esperada branch overnight limpa.'; exit 1; }
mkdir -p "$root/.overnight/tools"
exec 9>"$root/.overnight/lock"
flock -n 9 || exit 75
if [[ ${1:-} == --install ]]; then
  sudo apt-get update
  sudo apt-get install -y git gh curl jq ca-certificates build-essential python3 xz-utils unzip zip xvfb xauth util-linux dbus-x11 libsecret-1-0 libnss3 libgbm1 libgtk-3-0 libnotify4 libxss1 libxtst6 libarchive-tools rpm squashfs-tools
  if ! command -v docker >/dev/null; then sudo apt-get install -y docker.io; fi
fi
gh auth status --hostname github.com || { echo 'Execute gh auth login antes do goal.'; exit 1; }
if [[ ! -e $sdk ]]; then
  git -c credential.helper='!gh auth git-credential' clone --branch "$branch" https://github.com/IAPro-Community/IAPro-SDK.git "$sdk"
fi
[[ $(git -C "$sdk" branch --show-current) == "$branch" && -z $(git -C "$sdk" status --porcelain) ]]
[[ $(git -C "$sdk" remote get-url origin) =~ ^(https://github.com/|git@github.com:)IAPro-Community/IAPro-SDK(\.git)?$ ]]
cd "$root/.overnight/tools"
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
fetch() { curl --proto '=https' --proto-redir '=https' -fsSL --retry 3 "$1" -o "$2"; }
if [[ ! -x node/bin/node ]]; then
  url=https://nodejs.org/dist/latest-v22.x
  fetch "$url/SHASUMS256.txt" "$tmp/sums"
  file=$(awk '$2 ~ /^node-v22\.[0-9]+\.[0-9]+-linux-x64.tar.xz$/ {print $2}' "$tmp/sums")
  [[ -n $file ]]
  fetch "$url/$file" "$tmp/$file"
  (cd "$tmp"; awk -v f="$file" '$2==f' sums | sha256sum -c -)
  mkdir "$tmp/node"
  tar -xJf "$tmp/$file" -C "$tmp/node" --strip-components=1
  mv "$tmp/node" node
fi
fetch 'https://go.dev/dl/?mode=json&include=all' "$tmp/go.json"
for minor in 1.23 1.25 1.26; do
  [[ ! -x $minor/go/bin/go ]] || continue
  read -r file hash < <(jq -r --arg v "go$minor." '[.[]|select(.stable and (.version|startswith($v)))|.files[]|select(.os=="linux" and .arch=="amd64" and .kind=="archive")][0]|[.filename,.sha256]|@tsv' "$tmp/go.json")
  [[ $file =~ ^go[0-9.]+linux-amd64.tar.gz$ && $hash =~ ^[0-9a-f]{64}$ ]]
  fetch "https://go.dev/dl/$file" "$tmp/$file"
  (cd "$tmp"; echo "$hash  $file" | sha256sum -c -)
  mkdir -p "$minor"
  tar -xzf "$tmp/$file" -C "$minor"
done
export PATH="$PWD/node/bin:$PWD/1.26/go/bin:$PATH" GOWORK=off GOTOOLCHAIN=local
{ node -v; npm -v; for v in 1.23 1.25 1.26; do "$v/go/bin/go" version; done; } | tee ../versions
cd "$sdk/ui/react"
npm ci --ignore-scripts
cd "$app"
npm ci
if [[ ${1:-} == --install ]]; then
  npm exec --workspace apps/desktop -- playwright install --with-deps chromium
else
  npm exec --workspace apps/desktop -- playwright install chromium
fi
go mod download
go mod verify
docker info >/dev/null 2>&1 || echo 'Docker indisponível. Resolver antes do teste do pacote, sem elevar o agente.'
echo 'Preparação concluída. Execute bash scripts/overnight/run.sh inventory'
