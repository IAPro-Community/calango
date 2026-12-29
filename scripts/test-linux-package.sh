#!/usr/bin/env bash
# Valida o .deb do desktop em contêineres Docker limpos (issue #40):
#   1. instala uma versão anterior e sobe o daemon instalado (salva um item sintético no cofre);
#   2. atualiza para o .deb atual por cima e confere versão, arquivos, licenças e dependências;
#   3. sobe o daemon de novo sobre os mesmos dados, confere /healthz, identidade local, item do cofre e ausência
#      de segredos no log, inclusive após reiniciar de novo;
#   4. abre o app instalado em Xvfb e confere que ele sobe o daemon de resources/bin e grava
#      o log em ~/.config/Calango Desktop/logs/daemon.log sem o token;
#   5. remove (purge), confere que não sobrou nada do pacote e compara a base antes/depois.
# O pacote é instalado sem Recommends, para que as dependências declaradas bastem.
# A chave do cofre é aleatória e descartável; o keyring do sistema fica fora deste teste.
#
# Uso: bash scripts/test-linux-package.sh [arquivo.deb] [deb-anterior] [--same-version-distinct-builds]
#   IMAGES="debian:12 ubuntu:24.04" muda as imagens testadas.
#   Sem deb-anterior, o script reempacota o atual com a versão "<versão>~anterior" para testar a
#   atualização pelo dpkg (mesmo conteúdo, versão menor).
#   O opt-in --same-version-distinct-builds testa reinstalação de builds distintas, sem reempacotar.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
release_dir="$repo_root/apps/desktop/release"
deb="${1:-}"
if [[ -z "$deb" ]]; then
  deb="$(ls -t "$release_dir"/Calango-*-linux-amd64.deb 2>/dev/null | head -n 1 || true)"
fi
if [[ -z "$deb" || ! -f "$deb" ]]; then
  echo "pacote .deb não encontrado; rode antes: npm run desktop:package:linux" >&2
  exit 2
fi
deb="$(cd "$(dirname "$deb")" && pwd)/$(basename "$deb")"
previous="${2:-}"
same_version=false
if [[ "${3:-}" == --same-version-distinct-builds && -n "$previous" && $# == 3 ]]; then
  same_version=true
elif (( $# > 2 )); then
  echo "uso: $0 [arquivo.deb] [deb-anterior] [--same-version-distinct-builds]" >&2
  exit 2
fi
if [[ -n "$previous" && ! -f "$previous" ]]; then
  echo "pacote anterior informado não existe: $previous" >&2
  exit 2
fi
if [[ -n "$previous" ]]; then
  previous="$(cd "$(dirname "$previous")" && pwd)/$(basename "$previous")"
fi
images="${IMAGES:-debian:12@sha256:b67460dbc208490b4a9bc304fbf64bdbba683ac535343686e2fe5639eeffd9e6 ubuntu:24.04@sha256:541f4bc68ba6724c7bbf055e3f8e9fd1be134f690a5521a22e7904249ed82f09}"

echo "pacote: $deb"
sha256sum "$deb"

for image in $images; do
  echo "::group::$image"
  docker_args=(--rm -i
    -e "CALANGO_PACKAGE_SAME_VERSION=$same_version"
    -v "$deb:/pkg/current.deb:ro"
    -v "$repo_root/LICENSE:/src/LICENSE:ro"
    -v "$repo_root/NOTICE:/src/NOTICE:ro"
    -v "$repo_root/third_party:/src/third_party:ro")
  if [[ -n "$previous" ]]; then
    docker_args+=(-v "$previous:/pkg/previous.deb:ro")
  fi
  # As imagens base não trazem o pacote de certificados, então o apt não consegue
  # validar um espelho em HTTPS. O conjunto de CA do runner é montado em /runner-ca.crt
  # e copiado para o lugar canônico dentro do contêiner: montado direto no lugar
  # canônico, o pacote ca-certificates não conseguiria reescrever o arquivo.
  if [[ -f /etc/ssl/certs/ca-certificates.crt ]]; then
    docker_args+=(-v /etc/ssl/certs/ca-certificates.crt:/runner-ca.crt:ro)
  fi
  docker run "${docker_args[@]}" "$image" bash -s <<'IN_CONTAINER'
set -euo pipefail
export DEBIAN_FRONTEND=noninteractive
fail() { echo "FALHOU: $*" >&2; exit 1; }

# O espelho do apt pode ficar inalcançável no runner, e um update parcial sai com
# código 0 mesmo sem índices utilizáveis. Por isso a checagem é feita pelo candidato do
# curl, não pelo código do apt. As estratégias são tentadas em ordem: fontes como estão,
# as mesmas em HTTPS (o 443 costuma responder quando o 80 não) e, por último, um espelho
# alternativo. A instalação é só preparação do teste; a validação do .deb não muda.
if [[ -f /runner-ca.crt ]]; then
  mkdir -p /etc/ssl/certs
  cp /runner-ca.crt /etc/ssl/certs/ca-certificates.crt
fi
apt_has_curl() {
  apt-get update -qq >/dev/null 2>&1 || true
  apt-cache show curl >/dev/null 2>&1
}
apt_sources_https() {
  sed -i 's|http://|https://|g' /etc/apt/sources.list.d/ubuntu.sources /etc/apt/sources.list 2>/dev/null || true
}
apt_sources_mirror() {
  sed -i -E 's#https?://[a-z.]*archive\.ubuntu\.com/ubuntu/?#http://azure.archive.ubuntu.com/ubuntu/#g; s#https?://[a-z.]*security\.ubuntu\.com/ubuntu/?#http://azure.archive.ubuntu.com/ubuntu/#g' \
    /etc/apt/sources.list.d/ubuntu.sources /etc/apt/sources.list 2>/dev/null || true
}
if ! apt_has_curl; then
  apt_sources_https
  for attempt in 1 2; do
    if apt_has_curl; then break; fi
    sleep 10
  done
fi
if ! apt_has_curl; then
  apt_sources_mirror
  for attempt in 1 2; do
    if apt_has_curl; then break; fi
    sleep 10
  done
fi
apt-cache show curl >/dev/null 2>&1 || fail "índices do apt indisponíveis: nenhum espelho respondeu"
apt-get install -y -qq --no-install-recommends curl ca-certificates >/dev/null

version="$(dpkg-deb -f /pkg/current.deb Version)"
[[ "$(dpkg-deb -f /pkg/current.deb Package)" == calango-desktop ]] || fail "nome do pacote"
if [[ ! -f /pkg/previous.deb ]]; then
  work="$(mktemp -d)"
  dpkg-deb -R /pkg/current.deb "$work/pkg"
  sed -i "s/^Version: .*/Version: ${version}~anterior/" "$work/pkg/DEBIAN/control"
  dpkg-deb -b "$work/pkg" /tmp/previous.deb >/dev/null
  rm -rf "$work"
  previous=/tmp/previous.deb
else
  previous=/pkg/previous.deb
fi
previous_version="$(dpkg-deb -f "$previous" Version)"
[[ "$(dpkg-deb -f "$previous" Package)" == calango-desktop ]] || fail "nome do pacote anterior"
if [[ "${CALANGO_PACKAGE_SAME_VERSION:-false}" == true ]]; then
  [[ "$previous" == /pkg/previous.deb ]] || fail "a reinstalação exige um pacote anterior real"
  dpkg --compare-versions "$previous_version" eq "$version" || fail "versões diferentes: use o fluxo normal de atualização"
  work="$(mktemp -d)"
  dpkg-deb -x "$previous" "$work/previous"
  dpkg-deb -x /pkg/current.deb "$work/current"
  resources=opt/Calango/resources
  for payload in bin/calango app.asar; do
    [[ -s "$work/previous/$resources/$payload" && -s "$work/current/$resources/$payload" ]] ||
      fail "carga executável ausente nos pacotes: $payload"
  done
  if cmp -s "$work/previous/$resources/bin/calango" "$work/current/$resources/bin/calango" &&
    cmp -s "$work/previous/$resources/app.asar" "$work/current/$resources/app.asar"; then
    fail "os dois pacotes contêm o mesmo daemon e app; informe builds distintas"
  fi
  current_daemon_sum="$(sha256sum < "$work/current/$resources/bin/calango")"
  current_asar_sum="$(sha256sum < "$work/current/$resources/app.asar")"
  rm -rf -- "$work"
  operation=reinstalar
  apt_operation=(--reinstall)
else
  dpkg --compare-versions "$previous_version" lt "$version" || fail "versão anterior ($previous_version) não é menor que $version"
  operation=atualizar
  apt_operation=()
fi

daemon=/opt/Calango/resources/bin/calango
useradd -m tester
data_dir="$(su tester -c 'mktemp -d')"
key="$(head -c 32 /dev/urandom | base64)"
run_daemon() {
  local log="$1"
  su tester -c "CALANGO_VAULT_KEY='$key' CALANGO_DATA_DIR='$data_dir' CALANGO_ADDR=127.0.0.1:7317 $daemon >'$log' 2>&1 & echo \$!" >/tmp/daemon.pid
  for _ in $(seq 1 30); do
    if curl -fsS http://127.0.0.1:7317/healthz >/tmp/healthz 2>/dev/null; then return 0; fi
    sleep 1
  done
  cat "$log" >&2
  fail "daemon instalado não respondeu /healthz"
}
stop_daemon() {
  kill "$(cat /tmp/daemon.pid)"
  for _ in $(seq 1 20); do kill -0 "$(cat /tmp/daemon.pid)" 2>/dev/null || return 0; sleep 0.5; done
  fail "daemon não encerrou com SIGTERM"
}

read_token() {
  su tester -c "CALANGO_VAULT_KEY='$key' CALANGO_DATA_DIR='$data_dir' $daemon print-token"
}
vault_request() {
  local bearer="$1"
  shift
  # O cabeçalho sensível vai pelo stdin, não por argumentos do curl.
  printf 'header = "Authorization: Bearer %s"\n' "$bearer" | curl -fsS --config - "$@"
}
sentinel_name=linux-upgrade-smoke
sentinel_value="$(head -c 32 /dev/urandom | base64)"
assert_vault_retained() {
  local actual_token vault_items
  actual_token="$(read_token)"
  [[ "$actual_token" == "$previous_token" ]] || fail "credencial local mudou com os mesmos dados e chave"
  vault_items="$(vault_request "$previous_token" http://127.0.0.1:7317/v1/vault)"
  grep -qF "\"name\":\"$sentinel_name\"" <<<"$vault_items" || fail "item do cofre não sobreviveu"
  if grep -qF "$sentinel_value" <<<"$vault_items"; then fail "API do cofre devolveu o valor"; fi
}

echo "== instalar $previous_version"
apt-get install -y -qq --no-install-recommends "$previous" >/dev/null
[[ "$(dpkg-query -W -f '${Version}' calango-desktop)" == "$previous_version" ]] || fail "versão instalada"
run_daemon /tmp/daemon-previous.log
previous_token="$(read_token)"
[[ ${#previous_token} -ge 20 ]] || fail "print-token anterior vazio ou curto"
vault_request "$previous_token" -X PUT -H 'Content-Type: application/json' \
  --data "{\"value\":\"$sentinel_value\"}" "http://127.0.0.1:7317/v1/vault/$sentinel_name" >/dev/null
assert_vault_retained
stop_daemon
[[ -f "$data_dir/calango.db" ]] || fail "daemon anterior não criou calango.db"

echo "== $operation para $version"
apt-get install -y -qq --no-install-recommends "${apt_operation[@]}" /pkg/current.deb >/dev/null
[[ "$(dpkg-query -W -f '${Version}' calango-desktop)" == "$version" ]] || fail "versão após atualização"
if [[ "${CALANGO_PACKAGE_SAME_VERSION:-false}" == true ]]; then
  [[ "$(sha256sum < "$daemon")" == "$current_daemon_sum" ]] || fail "daemon instalado não corresponde à build atual"
  [[ "$(sha256sum < /opt/Calango/resources/app.asar)" == "$current_asar_sum" ]] || fail "app instalado não corresponde à build atual"
fi

echo "== arquivos"
for f in /opt/Calango/calango-desktop /opt/Calango/resources/app.asar "$daemon" \
  /usr/share/applications/calango-desktop.desktop /usr/share/icons/hicolor/512x512/apps/calango-desktop.png; do
  [[ -f "$f" ]] || fail "faltando: $f"
done
[[ -x "$daemon" ]] || fail "daemon sem permissão de execução"
[[ "$(readlink -f /usr/bin/calango-desktop)" == /opt/Calango/calango-desktop ]] || fail "/usr/bin/calango-desktop"
grep -q '^Exec=/opt/Calango/calango-desktop' /usr/share/applications/calango-desktop.desktop || fail "Exec do .desktop"
if find /opt/Calango -perm -o+w ! -type l | grep -q .; then fail "arquivo gravável por qualquer usuário em /opt/Calango"; fi

echo "== licenças (cópia integral)"
( cd /src && find LICENSE NOTICE third_party -type f ) | while read -r f; do
  cmp -s "/src/$f" "/opt/Calango/resources/legal/$f" || fail "legal/$f ausente ou diferente"
done
for f in third_party/iapro-sdk/LICENSE third_party/iapro-sdk/NOTICE; do
  [[ -s "/opt/Calango/resources/legal/$f" ]] || fail "legal/$f"
done

echo "== dependências das bibliotecas"
missing="$(ldd /opt/Calango/calango-desktop | grep 'not found' || true)"
[[ -z "$missing" ]] || fail "bibliotecas ausentes: $missing"

echo "== daemon instalado sobre os dados da versão anterior"
run_daemon /tmp/daemon.log
grep -q '"status":"ok"' /tmp/healthz || fail "healthz: $(cat /tmp/healthz)"
assert_vault_retained
stop_daemon
run_daemon /tmp/daemon-restarted.log
assert_vault_retained
stop_daemon
for value in "$previous_token" "$sentinel_value"; do
  if grep -qF "$value" /tmp/daemon.log /tmp/daemon-previous.log /tmp/daemon-restarted.log; then
    fail "log do daemon contém credencial ou valor do cofre"
  fi
done
echo "healthz: $(cat /tmp/healthz); credencial e metadados do cofre preservados após atualização e reinício"

echo "== app instalado (Electron em Xvfb) sobe o daemon embutido"
apt-get install -y -qq --no-install-recommends xvfb xauth procps >/dev/null
app_key="$(head -c 32 /dev/urandom | base64)"
su tester -c "CALANGO_VAULT_KEY='$app_key' CALANGO_ADDR=127.0.0.1:7318 xvfb-run -a calango-desktop --no-sandbox >/tmp/app.log 2>&1 &"
app_ok=""
for _ in $(seq 1 60); do
  if curl -fsS http://127.0.0.1:7318/healthz >/dev/null 2>&1; then app_ok=1; break; fi
  sleep 1
done
[[ -n "$app_ok" ]] || { tail -n 30 /tmp/app.log >&2; fail "app instalado não subiu o daemon"; }
pgrep -u tester -f "^$daemon\$" >/dev/null || fail "daemon filho não roda de $daemon"
app_log="/home/tester/.config/Calango Desktop/logs/daemon.log"
[[ -s "$app_log" ]] || fail "app não gravou $app_log"
app_token="$(su tester -c "CALANGO_VAULT_KEY='$app_key' $daemon print-token")"
if grep -qF "$app_token" "$app_log" /tmp/app.log; then fail "log do app contém o token"; fi
pkill -u tester -f calango-desktop || true
for _ in $(seq 1 20); do pgrep -u tester -f "^$daemon\$" >/dev/null || break; sleep 0.5; done
pkill -u tester -f "^$daemon\$" || true
echo "app: daemon de $daemon respondeu /healthz; log em $app_log sem o token"

echo "== remover"
state_checksum="$(sha256sum "$data_dir/calango.db")"
apt-get purge -y -qq calango-desktop >/dev/null
dpkg-query -W calango-desktop >/dev/null 2>&1 && fail "pacote ainda registrado"
for p in /opt/Calango /usr/bin/calango-desktop /usr/share/applications/calango-desktop.desktop \
  /usr/share/icons/hicolor/512x512/apps/calango-desktop.png /etc/alternatives/calango-desktop; do
  [[ -e "$p" || -L "$p" ]] && fail "sobrou após remoção: $p"
done
update-alternatives --query calango-desktop >/dev/null 2>&1 && fail "alternativa calango-desktop ainda registrada"
printf '%s\n' "$state_checksum" | sha256sum --check --status || fail "remoção alterou ou apagou a base do usuário"
echo "OK: $(. /etc/os-release && echo "$PRETTY_NAME"): instalar $previous_version, $operation para $version, daemon, licenças e remoção"
IN_CONTAINER
  echo "::endgroup::"
done
