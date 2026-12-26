#!/bin/sh
# Teste de ponta a ponta do nó de VPS sem Desktop (#72), num Docker aninhado e descartável.
#
#   sh deploy/test/vps-node-e2e.sh IMAGEM      # ex.: calango/calango:ci
#
# Usa os scripts reais de deploy/ dentro de um docker:dind próprio: nenhuma porta, volume ou
# contêiner do host é usado. Requer Docker com permissão para contêiner privilegiado. A chave
# é sintética e nenhum modelo é chamado.
set -eu

IMAGE=${1:?uso: vps-node-e2e.sh IMAGEM}
REPO=$(cd "$(dirname "$0")/../.." && pwd)
LAB=calango-vps-e2e-$(date +%s)-$$
KEY=chave-sintetica-de-teste-0123456789
STEP=0

ok() {
	STEP=$((STEP + 1))
	printf 'ok %d - %s\n' "$STEP" "$*"
}
fail() {
	printf 'FALHOU: %s\n' "$*" >&2
	exit 1
}
cleanup() {
	status=$?
	docker rm -f -v "$LAB" >/dev/null 2>&1 || true
	exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

lab() { docker exec -i -e CALANGO_TEST_LOOPBACK=1 "$LAB" "$@"; }
node() { lab docker compose -f /opt/calango/docker-compose.yml "$@" </dev/null; }

docker run -d --name "$LAB" --privileged -e DOCKER_TLS_CERTDIR= -v "$REPO/deploy:/deploy:ro" docker:29-dind >/dev/null
i=0
until lab docker info >/dev/null 2>&1 </dev/null; do
	i=$((i + 1))
	[ "$i" -lt 60 ] || fail "o Docker aninhado não iniciou"
	sleep 1
done
lab apk add --quiet --no-progress curl </dev/null
for image in "$IMAGE" caddy:2.10 busybox:1.37; do
	docker image inspect "$image" >/dev/null 2>&1 || docker pull -q "$image" >/dev/null
	docker save "$image" | lab docker load -q >/dev/null
done

lab sh /deploy/install.sh --domain calango.test --image "$IMAGE" --no-pull --tls-internal >/dev/null 2>&1 </dev/null || fail "o instalador falhou"
ok "instalação limpa"

prepare() { lab sh /deploy/prepare-agent.sh "$@" 2>&1; }
# api CAMINHO: consulta o nó de dentro do laboratório, pelo proxy TLS.
api() {
	# shellcheck disable=SC2016 # as variáveis são do shell de dentro do laboratório
	lab sh -euc '
		c="docker compose -f /opt/calango/docker-compose.yml"
		$c exec -T proxy cat /data/caddy/pki/authorities/local/root.crt >/tmp/ca.crt
		curl -fsS --cacert /tmp/ca.crt --resolve calango.test:18443:127.0.0.1 \
			-H "Authorization: Bearer $($c exec -T calango calango print-token)" "https://calango.test:18443$1"
	' sh "$1" </dev/null
}
count() { grep -o "$1" | wc -l | tr -d ' '; }

if out=$(printf 'chave com espaço\n' | prepare --name "Meu dia" --model modelo-teste --token-limit 200000 --key-stdin); then
	fail "aceitou uma chave inválida"
fi
[ "$(api /v1/provider-accounts | count 'anthropic/default')" = 0 ] || fail "a recusa deixou uma conta criada"
ok "chave inválida é recusada antes de gravar"

if out=$(prepare --name 'a"b' --model m --token-limit 1 --key-stdin </dev/null); then fail "aceitou aspas no nome"; fi
if out=$(prepare --name a --model m --token-limit 0 --key-stdin </dev/null); then fail "aceitou limite zero"; fi
ok "nome e limite inválidos são recusados"

out=$(printf '%s\n' "$KEY" | prepare --name "Meu dia" --model modelo-teste --token-limit 200000 --key-stdin) || fail "$out"
case "$out" in *"$KEY"*) fail "a chave apareceu na saída" ;; esac
agents=$(api /v1/agents)
[ "$(printf '%s' "$agents" | count '"name":"Meu dia"')" = 1 ] || fail "o agente não foi criado"
[ "$(printf '%s' "$agents" | count '"token_limit_month":200000')" = 1 ] || fail "o limite não foi gravado"
api /v1/vault | grep -q '"name":"anthropic-api-key"' || fail "a chave não está no cofre"
ok "conta, chave e agente criados sem Desktop"

out=$(prepare --name "Meu dia" --model modelo-teste --token-limit 200000 --keep-key </dev/null) || fail "$out"
[ "$(api /v1/agents | count '"name":"Meu dia"')" = 1 ] || fail "rodar de novo duplicou o agente"
out=$(printf '%s\n' "$KEY" | prepare --name "Segundo" --model modelo-teste --token-limit 1000 --account piloto-2 --key-stdin) || fail "$out"
api /v1/vault | grep -q '"name":"anthropic-piloto-2-api-key"' || fail "a segunda conta não tem chave própria"
ok "rodar de novo não duplica, e outra conta tem chave própria"

node logs --no-color 2>&1 | grep -q "$KEY" && fail "a chave apareceu nos logs"
[ -z "$(lab sh -c 'ls -d /tmp/tmp.* 2>/dev/null' </dev/null || true)" ] || fail "sobrou arquivo temporário"
ok "chave ausente dos logs e nenhum temporário deixado"
printf 'nó de VPS: %d verificações\n' "$STEP"
