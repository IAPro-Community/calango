#!/bin/sh
# Teste de ponta a ponta do nó de VPS sem Desktop (#72), num Docker aninhado e descartável.
#
#   sh deploy/test/vps-node-e2e.sh IMAGEM      # ex.: calango/calango:ci ou :ci-maestro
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

docker run -d --name "$LAB" --privileged -e DOCKER_TLS_CERTDIR= -v "$REPO/deploy:/deploy:ro" docker:29-dind@sha256:2e5afaf0dca61bfd7da2939d4d446772b9fdcd2f9da0d18a4613d4a454dfb30c >/dev/null
i=0
until lab docker info >/dev/null 2>&1 </dev/null; do
	i=$((i + 1))
	[ "$i" -lt 60 ] || fail "o Docker aninhado não iniciou"
	sleep 1
done
lab apk add --quiet --no-progress curl </dev/null
for image in "$IMAGE" caddy:2.10@sha256:c3d7ee5d2b11f9dc54f947f68a734c84e9c9666c92c88a7f30b9cba5da182adb busybox:1.37@sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028; do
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

token_hash() { node exec -T calango calango print-token | sha256sum; }
backup() { lab sh /deploy/backup.sh "$@" 2>&1 </dev/null; }
token=$(token_hash)
out=$(backup create /root/a.tar) || fail "$out"
api /healthz >/dev/null || fail "o nó não voltou depois do backup"
lab tar -xOf /root/a.tar ./calango.db </dev/null | grep -q "$KEY" && fail "a chave está em texto puro no backup"
lab grep -qF "$(lab cat /opt/calango/secrets/vault.key </dev/null)" /root/a.tar </dev/null && fail "a chave do cofre entrou no backup"
[ "$(lab stat -c %a /root/a.tar </dev/null)" = 600 ] || fail "o backup pode ser lido por outros usuários"
if out=$(backup create /root/a.tar); then fail "sobrescreveu um backup"; fi
ok "backup criado com o nó de volta, sem chave e só para o dono"

lab sh /deploy/install.sh --uninstall </dev/null >/dev/null 2>&1
lab docker volume rm calango_calango-data </dev/null >/dev/null
lab sh /deploy/install.sh --image "$IMAGE" --no-pull </dev/null >/dev/null 2>&1 || fail "a reinstalação falhou"
[ "$(api /v1/agents | count '"name":')" = 0 ] || fail "o volume novo deveria estar vazio"
[ "$(token_hash)" != "$token" ] || fail "o volume novo deveria ter outro token"
out=$(backup restore /root/a.tar --yes) || fail "$out"
[ "$(token_hash)" = "$token" ] || fail "o token não voltou"
[ "$(api /v1/agents | count '"name":')" = 2 ] || fail "os agentes não voltaram"
api /v1/vault | grep -q '"name":"anthropic-piloto-2-api-key"' || fail "o cofre não voltou"
ok "volume perdido é recuperado: token, agentes e cofre"

lab sh -c 'head -c 20000 /root/a.tar >/root/cortado.tar; echo x >/root/x; tar -C /root -cf /root/outro.tar ./x' </dev/null
for bad in cortado outro; do
	if out=$(backup restore "/root/$bad.tar" --yes); then fail "aceitou $bad.tar"; fi
done
if out=$(backup restore /root/a.tar); then fail "restaurou sem confirmação"; fi
[ "$(token_hash)" = "$token" ] || fail "uma recusa alterou os dados"
ok "arquivo cortado, de outra origem ou sem confirmação é recusado sem alterar dados"

# Um banco que o nó não abre: os dados que funcionavam precisam voltar.
lab sh -c 'mkdir /root/ruim; head -c 8192 /dev/urandom >/root/ruim/calango.db; tar -C /root/ruim -cf /root/ruim.tar .' </dev/null
if out=$(backup restore /root/ruim.tar --yes); then fail "disse que restaurou um banco inválido"; fi
[ "$(token_hash)" = "$token" ] || fail "os dados anteriores não voltaram"
[ "$(api /v1/agents | count '"name":')" = 2 ] || fail "os agentes anteriores não voltaram"
ok "restauração que o nó não abre é desfeita"

# Interrupção logo depois de os dados atuais serem salvos, isto é, durante a troca.
lab sh -c '
	rm -f /root/a.tar.antes*
	sh /deploy/backup.sh restore /root/a.tar --yes >/root/int.log 2>&1 &
	until ls /root/a.tar.antes* 2>/dev/null | grep -qv parcial; do sleep 0.02; done
	kill -TERM $!
	wait $! && exit 1
	grep -q "anteriores foram devolvidos" /root/int.log
' </dev/null || fail "a interrupção não devolveu os dados: $(lab cat /root/int.log </dev/null)"
[ "$(token_hash)" = "$token" ] || fail "o nó não voltou depois da interrupção"
[ "$(api /v1/agents | count '"name":')" = 2 ] || fail "os agentes sumiram depois da interrupção"
ok "restauração interrompida é desfeita"

CODEX_KEY=sk-chave-sintetica-do-codex-0123
codex_agent() { prepare --provider codex --name "Com ferramentas" --model modelo-teste --token-limit 1000 "$@"; }
if [ "$(docker image inspect --format '{{index .Config.Labels "calango.codex"}}' "$IMAGE")" = 1 ]; then
	if out=$(printf '%s\n' "$CODEX_KEY" | codex_agent --account default --key-stdin); then fail "aceitou a conta default, que perde o login"; fi
	if out=$(codex_agent --keep-key </dev/null); then fail "criou o agente sem login do Codex"; fi
	[ "$(api /v1/agents | count '"name":"Com ferramentas"')" = 0 ] || fail "a recusa deixou um agente criado"
	out=$(printf '%s\n' "$CODEX_KEY" | codex_agent --key-stdin) || fail "$out"
	case "$out" in *"$CODEX_KEY"*) fail "a chave do Codex apareceu na saída" ;; esac
	[ "$(api /v1/agents | count '"name":"Com ferramentas"')" = 1 ] || fail "o agente do Codex não foi criado"
	node up -d --force-recreate calango >/dev/null 2>&1
	i=0
	until node exec -T calango calango healthcheck >/dev/null 2>&1; do
		i=$((i + 1))
		[ "$i" -lt 30 ] || fail "o nó não voltou depois de recriado"
		sleep 1
	done
	out=$(codex_agent --keep-key </dev/null) || fail "o login do Codex se perdeu com o contêiner: $out"
	[ "$(node exec -T calango stat -c %a /data/accounts/codex/vps/auth.json)" = 600 ] || fail "o login do Codex pode ser lido por outros usuários"
	node logs --no-color 2>&1 | grep -q "$CODEX_KEY" && fail "a chave do Codex apareceu nos logs"
	ok "conta Codex com login no volume, mantido quando o contêiner é recriado"
else
	if out=$(printf '%s\n' "$CODEX_KEY" | codex_agent --key-stdin); then fail "aceitou Codex numa imagem que não o traz"; fi
	api /v1/provider-accounts | grep -q '"key":"codex/' && fail "a recusa deixou uma conta Codex criada"
	ok "imagem sem Codex recusa a conta Codex sem gravar nada"
fi

node logs --no-color 2>&1 | grep -q "$KEY" && fail "a chave apareceu nos logs"
[ -z "$(lab sh -c 'ls -d /tmp/tmp.* 2>/dev/null' </dev/null || true)" ] || fail "sobrou arquivo temporário"
ok "chave ausente dos logs e nenhum temporário deixado"
printf 'nó de VPS: %d verificações\n' "$STEP"
