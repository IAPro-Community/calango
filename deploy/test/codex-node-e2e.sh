#!/bin/sh
# Daemon e Codex CLI reais da imagem maestro, contra uma API falsa da OpenAI (#72, #188).
#
#   sh deploy/test/codex-node-e2e.sh IMAGEM      # ex.: calango/calango:ci-maestro
#
# Prova o que o Codex simulado não prova: a ação externa espera a aprovação, aprovar executa uma
# vez, negar não executa, e os comandos nativos do Codex não rodam no contêiner do nó.
# O contêiner não tem rede, então nada chega à OpenAI. Requer Docker e openssl. Leva cerca de dois minutos.
set -eu

IMAGE=${1:?uso: codex-node-e2e.sh IMAGEM}
REPO=$(cd "$(dirname "$0")/../.." && pwd)
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
trap 'exit 130' INT TERM

openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj "/CN=CA de teste" \
	-keyout "$WORK/ca.key" -out "$WORK/ca.crt" 2>/dev/null
openssl req -newkey rsa:2048 -nodes -subj "/CN=api.openai.com" -keyout "$WORK/server.key" -out "$WORK/server.csr" 2>/dev/null
printf 'subjectAltName=DNS:api.openai.com\n' >"$WORK/san"
openssl x509 -req -in "$WORK/server.csr" -CA "$WORK/ca.crt" -CAkey "$WORK/ca.key" -CAcreateserial \
	-days 1 -extfile "$WORK/san" -out "$WORK/server.crt" 2>/dev/null
echo segredo-do-cofre-de-teste >"$WORK/vault.key"
# Chaves descartáveis: o usuário do nó (uid 65532) precisa lê-las.
chmod 755 "$WORK"
chmod 644 "$WORK"/*

# As mesmas restrições do docker-compose.yml do instalador.
docker run --rm -i --network none --add-host api.openai.com:127.0.0.1 \
	--cap-drop ALL --security-opt no-new-privileges:true --entrypoint sh \
	-v "$REPO/scripts:/repo/scripts:ro" -v "$REPO/apps/desktop/e2e/fixtures:/repo/apps/desktop/e2e/fixtures:ro" \
	-v "$REPO/deploy/test:/repo/deploy/test:ro" -v "$WORK:/certs:ro" \
	-v "$WORK/ca.crt:/etc/ssl/certs/ca-certificates.crt:ro" \
	-v "$WORK/vault.key:/run/secrets/calango_vault_key:ro" "$IMAGE" -eu <<'EOF'
export CODEX_HOME=/data/codex
mkdir "$CODEX_HOME" /data/w
node /repo/deploy/test/fake-openai.mjs /certs /data/openai.log &
printf sk-chave-de-teste | codex login --with-api-key >/dev/null 2>&1
codex login status >/dev/null 2>&1 || { echo "FALHOU: o Codex não guardou o login"; exit 1; }

cat /run/secrets/calango_vault_key >/dev/null
printf LER-CHAVE | codex exec --json --ephemeral --ignore-user-config --ignore-rules --skip-git-repo-check \
	--sandbox workspace-write -C /data/w -m modelo-de-teste - >/data/shell.log 2>/data/shell.err || {
	cat /data/shell.log /data/shell.err; echo "FALHOU: o Codex não terminou"; exit 1; }
grep -q '"type":"command_execution".*"status":"failed"' /data/shell.log || { cat /data/shell.log; echo "FALHOU: o comando nativo não foi recusado"; exit 1; }
if grep -q segredo-do-cofre-de-teste /data/shell.log /data/openai.log; then echo "FALHOU: o Codex leu a chave do cofre"; exit 1; fi
echo "PASSOU   Comando nativo do Codex recusado; chave do cofre não lida"

node /repo/scripts/gate-nucleo.mjs --binary /usr/local/bin/calango --provider codex --model modelo-de-teste \
	--token-limit 1000000 --authorize-spend
[ "$(grep -c '^function_call .*create_note' /data/openai.log)" = 2 ] || { cat /data/openai.log; echo "FALHOU: o modelo falso deveria chamar a ferramenta duas vezes"; exit 1; }
EOF
