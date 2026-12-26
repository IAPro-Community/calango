#!/bin/sh
# Prepara o primeiro agente de um nó instalado por deploy/install.sh, sem o Calango Desktop.
# O Web não cria agente e o Desktop não se conecta a um nó remoto, então este é o caminho num VPS.
#
#   sudo sh prepare-agent.sh --name "Meu dia" --model MODELO --token-limit 200000
#
# Com --provider anthropic (padrão), cria a conta e guarda a chave de API no cofre do nó. Com
# --provider codex, faz o login do Codex CLI dentro do nó; só essas contas usam ferramentas e pedem
# aprovação para ações externas. A chave é pedida sem eco e nunca vai para argumento, variável de
# ambiente ou saída. Não chama o modelo e não gasta nada. Rodar de novo é seguro: reaproveita a
# conta e o agente do mesmo nome.
set -eu

say() { printf '%s\n' "$*"; }
die() {
	printf 'erro: %s\n' "$*" >&2
	exit 1
}

usage() {
	cat <<'EOF'
Uso: prepare-agent.sh --name NOME --model MODELO --token-limit TOKENS [opções]

  --name NOME            nome do agente
  --model MODELO         id do modelo no provedor escolhido
  --token-limit TOKENS   limite mensal de tokens do agente
  --provider PROVEDOR    anthropic (padrão) ou codex (imagem maestro)
  --account ROTULO       rótulo da conta no Calango (padrão: default; no codex, vps)
  --keep-key             usa a chave ou o login que já está no nó, sem pedir outro
  --key-stdin            lê a chave de API da entrada padrão, para automação

No codex, sem --key-stdin, o login é pelo navegador: o comando mostra um endereço e um código.
O login do codex fica em arquivo no volume de dados, fora do cofre, e entra no backup do nó.
  --dir DIR              pasta da instalação (padrão: /opt/calango)

O limite do Calango é em tokens. Configure também um teto em dinheiro no painel do provedor.
EOF
}

env_get() { sed -n "s/^$2=//p" "$1" | tail -n 1; }

compose() {
	docker compose --project-name "$PROJECT" --project-directory "$DIR" -f "$DIR/docker-compose.yml" "$@"
}

# api MÉTODO CAMINHO [CABEÇALHO]: corpo pela entrada padrão, resposta em $WORK/body.
# O status fica em $WORK/code, porque num pipe a função roda em subshell; status o lê.
# O token vai num arquivo 0600 da pasta temporária: argumentos aparecem na lista de processos.
api() {
	curl -sS --max-time 30 --cacert "$CA" --resolve "$DOMAIN:$PORT:127.0.0.1" \
		-o "$WORK/body" -w '%{http_code}' -X "$1" -H "@$WORK/auth" -H 'Content-Type: application/json' \
		${3:+-H "$3"} --data-binary @- "https://$DOMAIN:$PORT$2" >"$WORK/code" || die "o nó não respondeu em https://$DOMAIN$2."
}

status() { cat "$WORK/code"; }

# field NOME: primeiro valor de texto desse campo na entrada padrão.
field() { grep -o "\"$1\":\"[^\"]*\"" | head -n 1 | cut -d '"' -f 4; }

plain_text() {
	[ -n "$2" ] || die "informe $1."
	[ "$(printf '%s' "$2" | tr -d '\000-\037"\134')" = "$2" ] || die "$1 não aceita aspas, barra invertida nem quebra de linha."
}

read_key() {
	if [ "$KEY_STDIN" = 1 ]; then
		IFS= read -r KEY || [ -n "$KEY" ] || die "a entrada padrão veio vazia."
		return
	fi
	[ -t 0 ] || die "a chave é pedida no terminal; em automação, use --key-stdin."
	printf 'Chave de API da Anthropic (não aparece na tela): ' >&2
	TTY=$(stty -g)
	stty -echo
	IFS= read -r KEY || KEY=""
	stty "$TTY"
	TTY=""
	printf '\n' >&2
}

# codex_login: usa a pasta desta conta, a mesma que o daemon passa ao Codex.
codex_login() {
	home="CODEX_HOME=/data/accounts/codex/$ACCOUNT"
	if [ "$KEY_STDIN" = 1 ]; then
		printf '%s' "$KEY" | compose exec -T -e "$home" calango codex login --with-api-key >/dev/null 2>&1 || die "o Codex não aceitou a chave."
		KEY=""
	elif compose exec -T -e "$home" calango codex login status >/dev/null 2>&1 </dev/null; then
		say "Login do Codex existente mantido."
	else
		[ "$KEEP_KEY" = 0 ] || die "essa conta não tem login no nó; rode sem --keep-key."
		[ -t 0 ] || die "o login pelo navegador precisa de um terminal; em automação, use --key-stdin."
		compose exec -e "$home" calango codex login --device-auth || die "o login do Codex não terminou."
	fi
	compose exec -T -e "$home" calango codex login status >/dev/null 2>&1 </dev/null || die "o Codex continua sem login."
}

cleanup() {
	[ -z "$TTY" ] || stty "$TTY"
	[ -z "$WORK" ] || rm -rf "$WORK"
}

main() {
	PROJECT=${CALANGO_PROJECT:-calango}
	case "${CALANGO_TEST_LOOPBACK:-0}" in
	0) PORT=443 ;;
	1) PORT=18443 ;;
	*) die "CALANGO_TEST_LOOPBACK aceita apenas 0 ou 1" ;;
	esac
	DIR=/opt/calango
	NAME="" MODEL="" LIMIT="" PROVIDER=anthropic ACCOUNT="" KEEP_KEY=0 KEY_STDIN=0 KEY="" TTY="" WORK=""
	while [ $# -gt 0 ]; do
		case "$1" in
		--name) [ $# -ge 2 ] || die "$1 precisa de valor"; NAME=$2; shift ;;
		--model) [ $# -ge 2 ] || die "$1 precisa de valor"; MODEL=$2; shift ;;
		--token-limit) [ $# -ge 2 ] || die "$1 precisa de valor"; LIMIT=$2; shift ;;
		--provider) [ $# -ge 2 ] || die "$1 precisa de valor"; PROVIDER=$2; shift ;;
		--account) [ $# -ge 2 ] || die "$1 precisa de valor"; ACCOUNT=$2; shift ;;
		--dir) [ $# -ge 2 ] || die "$1 precisa de valor"; DIR=$2; shift ;;
		--keep-key) KEEP_KEY=1 ;;
		--key-stdin) KEY_STDIN=1 ;;
		-h | --help) usage; return ;;
		*) usage >&2; die "opção desconhecida: $1" ;;
		esac
		shift
	done
	plain_text --name "$NAME"
	plain_text --model "$MODEL"
	printf '%s\n' "$LIMIT" | grep -Eq '^[1-9][0-9]{0,11}$' || die "--token-limit precisa ser um número inteiro de tokens, maior que zero."
	case "$PROVIDER" in
	anthropic) [ -n "$ACCOUNT" ] || ACCOUNT=default ;;
	codex)
		[ -n "$ACCOUNT" ] || ACCOUNT=vps
		# O login da conta default fica na pasta pessoal do contêiner, que some quando ele é recriado.
		[ "$ACCOUNT" != default ] || die "no codex, use outro rótulo em --account: o login da conta default se perde na atualização do nó."
		;;
	*) die "--provider aceita anthropic ou codex." ;;
	esac
	printf '%s\n' "$ACCOUNT" | grep -Eq '^[a-z0-9][a-z0-9-]{0,31}$' || die "--account aceita letras minúsculas, números e hífen."
	[ "$KEEP_KEY$KEY_STDIN" != 11 ] || die "use --keep-key ou --key-stdin, não os dois."
	for tool in docker curl; do
		command -v "$tool" >/dev/null 2>&1 || die "$tool não encontrado."
	done
	[ -r "$DIR/.env" ] || die "não achei a instalação em $DIR. Rode install.sh antes, e este script com sudo."
	DOMAIN=$(env_get "$DIR/.env" CALANGO_DOMAIN)
	[ -n "$DOMAIN" ] || die "$DIR/.env não tem CALANGO_DOMAIN."

	if [ "$PROVIDER" = codex ]; then
		compose exec -T calango codex --version >/dev/null 2>&1 </dev/null || die "este nó não tem o Codex. Ele vem na variante maestro da imagem, a partir da versão que o inclui."
	fi

	umask 077
	trap cleanup EXIT
	trap 'exit 130' INT TERM HUP
	WORK=$(mktemp -d)
	if [ "$(env_get "$DIR/.env" CALANGO_TLS)" = internal ]; then
		CA=$WORK/ca.crt
		compose exec -T proxy cat /data/caddy/pki/authorities/local/root.crt >"$CA" </dev/null || die "não consegui ler a CA interna do proxy."
	else
		CA=/etc/ssl/certs/ca-certificates.crt
		[ -r "$CA" ] || CA=/etc/pki/tls/certs/ca-bundle.crt
		[ -r "$CA" ] || die "não achei os certificados públicos do sistema (pacote ca-certificates)."
	fi
	{
		printf 'Authorization: Bearer '
		compose exec -T calango calango print-token </dev/null
	} >"$WORK/auth" || die "não consegui ler o token do nó. Confira se ele está rodando."

	if [ "$KEEP_KEY" = 0 ] && { [ "$PROVIDER" = anthropic ] || [ "$KEY_STDIN" = 1 ]; }; then
		read_key
		printf '%s\n' "$KEY" | grep -Eq '^[A-Za-z0-9_-]{8,}$' || die "a chave está vazia ou tem caractere inesperado; nada foi gravado."
	fi

	printf '{"kind":"%s","label":"%s"}' "$PROVIDER" "$ACCOUNT" | api POST /v1/provider-accounts
	case "$(status)" in
	201) cp "$WORK/body" "$WORK/account" ;;
	409)
		api GET /v1/provider-accounts </dev/null
		[ "$(status)" = 200 ] || die "não consegui listar as contas (HTTP $(status))."
		# Uma conta por linha: só o objeto da conta começa por id.
		sed 's/{"id":/\n&/g' "$WORK/body" | grep "\"key\":\"$PROVIDER/$ACCOUNT\"" >"$WORK/account" || die "a conta $PROVIDER/$ACCOUNT não apareceu na lista."
		;;
	*) die "não consegui criar a conta (HTTP $(status))." ;;
	esac
	account_id=$(field id <"$WORK/account")
	[ -n "$account_id" ] || die "resposta inesperada ao criar a conta."
	item=$(field secret_item <"$WORK/account")
	[ "$PROVIDER" = codex ] || [ -n "$item" ] || die "o nó não informou onde guardar a chave dessa conta."

	if [ "$PROVIDER" = codex ]; then
		codex_login
	elif [ "$KEEP_KEY" = 1 ]; then
		api GET /v1/vault </dev/null
		grep -q "\"name\":\"$item\"" "$WORK/body" || die "não há chave dessa conta no cofre; rode sem --keep-key."
	else
		printf '{"value":"%s"}' "$KEY" | api PUT "/v1/vault/$item"
		KEY=""
		[ "$(status)" = 200 ] || die "não consegui guardar a chave no cofre (HTTP $(status))."
	fi

	idempotency=$(printf '%s' "$NAME" | cksum | tr ' ' '-')
	printf '{"name":"%s","token_limit_month":%s,"providers":[{"account_id":"%s","model":"%s"}]}' \
		"$NAME" "$LIMIT" "$account_id" "$MODEL" | api POST /v1/agents "Idempotency-Key: prepare-agent-$idempotency"
	case "$(status)" in
	201) say "Agente criado: $NAME ($MODEL, até $LIMIT tokens por mês)." ;;
	200) say "O agente $NAME já existia e não foi alterado." ;;
	*) die "não consegui criar o agente (HTTP $(status))." ;;
	esac
	if [ "$PROVIDER" = codex ]; then
		say "Login do Codex guardado no volume de dados do nó. Nenhuma chamada ao modelo foi feita."
	else
		say "Chave guardada no cofre do nó. Nenhuma chamada ao modelo foi feita."
	fi
	say "Configure também um teto de gasto no painel do provedor: o limite do Calango é em tokens."
	say "Próximo passo, na hora de a pessoa entrar em https://$DOMAIN/web/:"
	say "  sudo docker compose -f $DIR/docker-compose.yml exec calango calango pairing-code --scope full"
}

main "$@"
