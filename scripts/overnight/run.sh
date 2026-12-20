#!/usr/bin/env bash
set -euo pipefail
umask 077
app=$(cd "$(dirname "$0")/../.." && pwd -P)
root=$(dirname "$app")
sdk=$root/IAPro-SDK
state=$root/.overnight
mkdir -p "$state"
exec 9>"$state/lock"
flock -n 9 || { echo 'Outra execução ativa'; exit 75; }
for d in "$app" "$sdk"; do
  [[ $(git -C "$d" branch --show-current) == integration/overnight-linux ]] || exit 65
done
export PATH="$state/tools/node/bin:$state/tools/1.26/go/bin:$PATH" GOWORK=off GOTOOLCHAIN=local
out=$(mktemp -d "$state/run-XXXXXXXX")
echo "$out"
cd "$app"
for d in "$app" "$sdk"; do
  git -C "$d" rev-parse HEAD >> "$out/heads"
  git -C "$d" status --porcelain >> "$out/dirty"
done
failed=0
step() {
  local name=$1 rc=0
  shift
  echo "Iniciando $name"
  timeout -k 30s 45m "$@" >"$out/$name.log" 2>&1 || rc=$?
  printf '%s\t%s\n' "$name" "$rc" | tee -a "$out/results.tsv"
  if ((rc)); then failed=1; fi
}
inventory() {
  for repo in calango IAPro-SDK; do
    for kind in issues pulls; do
      gh api --paginate "repos/IAPro-Community/$repo/$kind?state=open&per_page=100" > "$out/pages"
      jq -es 'add | map(select(.pull_request==null)) | unique_by(.number)' "$out/pages" > "$out/$repo-$kind.json"
      jq -r --arg repo "$repo" --arg kind "$kind" '.[]|[$repo,$kind,.number,.title,.head.sha,.base.ref,.updated_at]|@tsv' "$out/$repo-$kind.json" >> "$out/queue.tsv"
    done
  done
  rm -f "$out/pages"
  wc -l "$out/queue.tsv"
}
verify() {
  for v in 1.23 1.25 1.26; do
    step "sdk-$v" /usr/bin/env PATH="$state/tools/$v/go/bin:$PATH" bash -ec 'cd "$1"; go version | grep -F "go$2."; go vet ./...; go test -count=1 ./...' _ "$sdk" "$v"
  done
  step sdk-race bash -ec 'cd "$1"; go test -race -count=1 ./...' _ "$sdk"
  step sdk-react bash -ec 'cd "$1/ui/react"; npm test; npm run typecheck; npm pack --dry-run' _ "$sdk"
  step pin bash -ec 'go mod verify; go list -m -json github.com/IAPro-Community/IAPro-SDK | jq -e ".Replace == null and .Version != null"'
  step quality npm run quality
  step race go test -race -count=1 -timeout 10m ./...
  step harness bash -ec 'npm run web:build; npm run desktop:build'
  if grep -qx $'harness\t0' "$out/results.tsv"; then
    step e2e npm run desktop:e2e -- --retries=0
  else
    echo 'E2E bloqueado pelo build' >> "$out/skips"
  fi
}
package_linux() {
  step smoke node scripts/daemon-smoke.mjs --summary "$out/smoke.md"
  step package bash -ec 'umask 022; CALANGO_ALLOW_DEV_PACKAGE=1 npm run desktop:package:linux'
  if grep -qx $'package\t0' "$out/results.tsv"; then
    step checksums bash -ec 'cd apps/desktop/release; shopt -s nullglob; a=(Calango-*-linux-x86_64.AppImage); d=(Calango-*-linux-amd64.deb); [[ ${#a[@]} == 1 && ${#d[@]} == 1 ]]; sha256sum "${a[0]}" "${d[0]}" > "$1/SHA256SUMS"; sha256sum -c "$1/SHA256SUMS"' _ "$out"
    step upgrade npm run desktop:package:linux:test
  fi
}
case ${1:-all} in
 inventory) inventory ;;
 verify) verify ;;
 package) package_linux ;;
 all) inventory; verify; package_linux ;;
 *) echo 'Use inventory, verify, package ou all'; exit 64 ;;
esac
for d in "$app" "$sdk"; do
  git -C "$d" diff --check || failed=1
  git -C "$d" rev-parse HEAD >> "$out/end"
  git -C "$d" status --porcelain >> "$out/dirty"
done
cmp "$out/heads" "$out/end" || failed=1
if [[ -s $out/dirty ]]; then echo 'Árvore alterada. Conferir dirty antes de aceitar.'; failed=1; fi
exit "$failed"
