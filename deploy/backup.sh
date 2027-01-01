#!/bin/sh
# Backup e restauração dos dados de um nó instalado por deploy/install.sh.
#
#   sudo sh backup.sh create  /caminho/calango.tar
#   sudo sh backup.sh restore /caminho/calango.tar
#
# O nó para durante a cópia, porque copiar o SQLite em uso pode perder gravações, e volta depois.
# O arquivo contém conversas privadas e o login das contas Codex, se houver, e NÃO contém a chave do
# cofre: guarde os dois cifrados, fora do VPS e separados. Restaurar troca todos os dados do nó; os atuais são salvos antes, ao lado do backup.
set -eu

say() { printf '%s\n' "$*"; }
die() {
	printf 'erro: %s\n' "$*" >&2
	exit 1
}

usage() {
	cat <<'EOF'
Uso: backup.sh create ARQUIVO.tar [--dir DIR]
     backup.sh restore ARQUIVO.tar [--dir DIR] [--yes]

  create    para o nó, copia o volume de dados e religa o nó
  restore   troca os dados do nó pelos do arquivo; pede confirmação, salvo com --yes
  --dir     pasta da instalação (padrão: /opt/calango)

O arquivo inclui o login das contas Codex do nó, se houver: trate-o como credencial.
A chave do cofre (DIR/secrets/vault.key) não entra no arquivo. Sem ela, os segredos não voltam.
EOF
}

compose() {
	docker compose --project-name "$PROJECT" --project-directory "$DIR" -f "$DIR/docker-compose.yml" "$@" </dev/null
}

# volume MODO COMANDO...: roda no volume de dados, sem rede, num contêiner descartável.
volume() {
	mode=$1
	shift
	docker run --rm -i --network none -v "$VOLUME:/data:$mode" "$TOOLS" "$@"
}

start_node() {
	compose start calango >/dev/null 2>&1 || die "não consegui religar o nó. Veja: docker compose -f $DIR/docker-compose.yml logs calango"
	i=0
	until compose exec -T calango /usr/local/bin/calango healthcheck >/dev/null 2>&1; do
		i=$((i + 1))
		[ "$i" -lt 30 ] || return 1
		# Um nó que não abre os dados fica reiniciando; não adianta esperar o prazo inteiro.
		[ "$(docker inspect --format '{{.RestartCount}}' "$(compose ps -aq calango)")" -lt 4 ] || return 1
		sleep 2
	done
}

stop_node() {
	STOPPED=1
	compose stop calango >/dev/null 2>&1 || die "não consegui parar o nó; nada foi copiado."
	# Um encerramento limpo fecha o SQLite e remove o WAL.
	if volume ro sh -c 'ls /data/calango.db-wal /data/calango.db-journal 2>/dev/null' </dev/null | grep -q .; then
		die "o banco não fechou de forma limpa; nada foi copiado. Religue o nó, espere e tente de novo."
	fi
}

# save DESTINO: grava o volume em DESTINO, que só aparece completo e conferido.
save() {
	PARTIAL=$1.parcial.$$
	volume ro tar -C /data -cf - . </dev/null >"$PARTIAL" || die "a cópia falhou; nenhum backup foi criado."
	check "$PARTIAL" || die "a cópia não passou na conferência; nenhum backup foi criado."
	mv "$PARTIAL" "$1"
	PARTIAL=""
}

# check ARQUIVO: o tar abre até o fim e tem o banco na raiz.
check() { tar -tf "$1" 2>/dev/null >"$LIST" && grep -qx './calango.db' "$LIST"; }

cleanup() {
	status=$?
	trap - EXIT
	[ -z "$PARTIAL" ] || rm -f "$PARTIAL"
	[ -z "$LIST" ] || rm -f "$LIST"
	if [ -n "$UNDO" ]; then
		# A troca falhou ou foi interrompida: volta aos dados que funcionavam.
		compose stop calango >/dev/null 2>&1 || true
		if replace <"$UNDO"; then
			printf '%s\n' "Os dados anteriores foram devolvidos." >&2
		else
			printf 'aviso: %s\n' "não consegui devolver os dados anteriores; eles estão em $UNDO. O nó ficou parado." >&2
			exit "$status"
		fi
	fi
	if [ "$STOPPED" = 1 ]; then
		start_node || printf 'aviso: %s\n' "o nó não ficou saudável; veja os logs." >&2
	fi
	exit "$status"
}

create() {
	[ ! -e "$FILE" ] || die "$FILE já existe; escolha outro nome."
	stop_node
	save "$FILE"
	start_node || die "o backup foi criado, mas o nó não ficou saudável."
	STOPPED=0
	say "Backup criado: $FILE"
	say "Guarde-o cifrado e fora do VPS. A chave $DIR/secrets/vault.key não está nele: guarde-a à parte."
}

restore() {
	[ -r "$FILE" ] || die "não consigo ler $FILE."
	check "$FILE" || die "$FILE não é um backup completo do Calango; nada foi alterado."
	SAFETY=$FILE.antes-da-restauracao.$(date -u +%Y%m%dT%H%M%SZ)
	if [ "$YES" = 0 ]; then
		[ -t 0 ] || die "confirme no terminal ou use --yes."
		printf 'Isto troca todos os dados do nó pelos de %s. Digite RESTAURAR para continuar: ' "$FILE" >&2
		read -r answer || answer=""
		[ "$answer" = RESTAURAR ] || die "cancelado; nada foi alterado."
	fi
	stop_node
	save "$SAFETY"
	say "Dados atuais salvos em $SAFETY"
	UNDO=$SAFETY
	replace <"$FILE" || die "não consegui gravar os dados de $FILE. Confira o espaço em disco."
	start_node || die "o nó não abriu os dados de $FILE. Confira a chave do cofre e a versão da imagem."
	UNDO=""
	STOPPED=0
	say "Dados restaurados de $FILE. O nó está saudável."
}

# replace: apaga o volume e extrai o tar da entrada padrão, mantendo dono e permissões.
replace() { volume rw sh -c 'find /data -mindepth 1 -delete && tar -C /data -xpf -'; }

main() {
	PROJECT=${CALANGO_PROJECT:-calango}
	TOOLS=busybox:1.37@sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028
	DIR=/opt/calango
	ACTION="" FILE="" YES=0 STOPPED=0 PARTIAL="" LIST="" UNDO=""
	while [ $# -gt 0 ]; do
		case "$1" in
		--dir) [ $# -ge 2 ] || die "$1 precisa de valor"; DIR=$2; shift ;;
		--yes) YES=1 ;;
		-h | --help) usage; return ;;
		-*) usage >&2; die "opção desconhecida: $1" ;;
		*)
			if [ -z "$ACTION" ]; then ACTION=$1
			elif [ -z "$FILE" ]; then FILE=$1
			else die "argumento a mais: $1"; fi
			;;
		esac
		shift
	done
	case "$ACTION" in
	create | restore) ;;
	*) usage >&2; die "use create ou restore." ;;
	esac
	case "$FILE" in
	/*) ;;
	*) die "informe o caminho absoluto do arquivo." ;;
	esac
	[ -r "$DIR/docker-compose.yml" ] || die "não achei a instalação em $DIR. Rode com sudo."
	VOLUME=${PROJECT}_calango-data
	docker volume inspect "$VOLUME" >/dev/null 2>&1 || die "o volume $VOLUME não existe."

	umask 077
	trap cleanup EXIT
	trap 'exit 130' INT TERM HUP
	LIST=$(mktemp)
	"$ACTION"
}

main "$@"
