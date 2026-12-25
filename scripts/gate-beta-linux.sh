#!/usr/bin/env bash
# Roteiro assistido do gate do beta Linux (#285), para rodar no Pop!_OS real.
# Uso: bash scripts/gate-beta-linux.sh <artefato.zip> [relatorio.md]
#   O zip é o artefato calango-linux-interno-nao-assinado-x64, como baixado do GitHub Actions.
# Antes de qualquer instalação, confere o conteúdo exato, os checksums e se o zip é o que a CI
# da develop publicou; se algo divergir, para ali. Depois pergunta o que só a pessoa vê. Não
# instala, não usa sudo, não lê conteúdo do Calango e não envia nada: a única rede é a consulta
# pública ao GitHub (gh). O relatório fica no computador; revise antes de publicar. Resposta
# sem demonstração deve ser "n" ou "p" (pendente).
set -uo pipefail
repo=IAPro-Community/calango
artifact=calango-linux-interno-nao-assinado-x64
zip="${1:-}"
report="${2:-gate-beta-linux-$(date +%Y%m%d-%H%M).md}"
if [ ! -f "$zip" ] || ! command -v unzip >/dev/null; then
  echo "uso: $0 <artefato.zip> [relatorio.md] (requer unzip)" >&2
  exit 2
fi
work="$(mktemp -d)" || exit 2
trap 'rm -rf -- "$work"' EXIT
dir="$work/apps/desktop/release"
data="${XDG_CONFIG_HOME:-$HOME/.config}/calango/calango.db"
failed=0
pending=0

line() { printf '%s\n' "$*" >>"$report"; }
result() { # item, estado, detalhe
  line "| $1 | $2 | $3 |"
  case "$2" in FALHOU) failed=$((failed + 1)) ;; PENDENTE) pending=$((pending + 1)) ;; esac
  printf '%-9s %s\n' "$2" "$1"
}
auto() { # item, comando
  local item="$1"
  shift
  if "$@" >/dev/null 2>&1; then result "$item" PASSOU "conferido pelo script"; else result "$item" FALHOU "conferido pelo script"; fi
}
ask() { # item, instrução
  local answer=""
  printf '\n%s\n  %s\n' "$1" "$2"
  read -r -p "  Funcionou? [s]im / [n]ão / [p]endente: " answer || answer=p
  case "$answer" in
    s | S) result "$1" PASSOU "observado pela pessoa" ;;
    n | N) result "$1" FALHOU "observado pela pessoa" ;;
    *) result "$1" PENDENTE "não demonstrado" ;;
  esac
}
wait_for() { read -r -p "$1 Pressione Enter ao terminar. " _ || true; }
installed() { dpkg-query -W -f='${Status} ${Version}' calango-desktop 2>/dev/null; }
# Builds diferentes têm a mesma versão; o que identifica o pacote instalado é a lista de md5.
same_build() {
  local want
  want="$(dpkg-deb -I "$deb" md5sums 2>/dev/null)" && [ -n "$want" ] &&
    [[ "$(installed)" = "install ok installed "* ]] &&
    [ "$(dpkg-query --control-show calango-desktop md5sums 2>/dev/null)" = "$want" ]
}

stop() { # motivo
  line ""
  line "Interrompido antes da instalação: $1"
  printf '\nINTERROMPIDO: %s\nNão instale este pacote. Relatório: %s\n' "$1" "$report" >&2
  exit 1
}
# exact_contents exige um .deb, um AppImage, ORIGEM.txt e SHA256SUMS, sem nada a mais, e um
# manifesto que cite exatamente os três primeiros.
exact_contents() {
  local names listed
  names="$(cd "$dir" && find . -mindepth 1 -printf '%y %P\n' | LC_ALL=C sort)" || return 1
  [ "$(grep -cE '^f Calango-[0-9A-Za-z.+~-]+-linux-amd64\.deb$' <<<"$names")" = 1 ] || return 1
  [ "$(grep -cE '^f Calango-[0-9A-Za-z.+~-]+-linux-x86_64\.AppImage$' <<<"$names")" = 1 ] || return 1
  grep -qx 'f ORIGEM.txt' <<<"$names" && grep -qx 'f SHA256SUMS' <<<"$names" || return 1
  [ "$(wc -l <<<"$names")" = 4 ] || return 1
  listed="$(sed -nE 's/^[0-9a-f]{64} [ *](.+)$/f \1/p' "$dir/SHA256SUMS" | LC_ALL=C sort)"
  [ "$(wc -l <"$dir/SHA256SUMS")" = 3 ] && [ "$listed" = "$(grep -vx 'f SHA256SUMS' <<<"$names")" ]
}

os="$(. /etc/os-release && echo "$PRETTY_NAME")"
: >"$report" || exit 2
line "# Gate do beta Linux (#285)"
line ""
line "- Data: $(date +%Y-%m-%d)"
line "- Sistema: $os, kernel $(uname -r), $(uname -m)"
line "- Sessão: ${XDG_CURRENT_DESKTOP:-desconhecida}, ${XDG_SESSION_TYPE:-desconhecida}"

unzip -q "$zip" -d "$work" 2>/dev/null || stop "o zip não pôde ser aberto"
exact_contents || stop "o artefato não tem exatamente um .deb, um AppImage, ORIGEM.txt e SHA256SUMS"
(cd "$dir" && sha256sum --check --strict --status SHA256SUMS) || stop "checksum divergente"
commit="$(sed -nE 's/^commit ([0-9a-f]{40})$/\1/p' "$dir/ORIGEM.txt")"
run="$(sed -nE 's/^run ([0-9]+)$/\1/p' "$dir/ORIGEM.txt")"
{ [ -n "$commit" ] && [ -n "$run" ]; } || stop "ORIGEM.txt sem commit ou execução"

# Os hashes de dentro do zip não provam de onde ele veio; quem prova é o registro do GitHub.
digest="sha256:$(sha256sum "$zip" | cut -d' ' -f1)"
query_run='[.head_sha, .head_branch, .event, .path, .conclusion] | join(" ")'
query_digest=".artifacts[] | select(.name == \"$artifact\") | .digest"
if remote_run="$(gh api "repos/$repo/actions/runs/$run" --jq "$query_run" 2>/dev/null)" &&
  remote_digest="$(gh api "repos/$repo/actions/runs/$run/artifacts" --jq "$query_digest" 2>/dev/null)"; then
  [ "$remote_run" = "$commit develop push .github/workflows/ci.yml success" ] ||
    stop "a execução $run não é uma CI verde da develop no commit $commit"
  [ "$remote_digest" = "$digest" ] || stop "o zip não é o que a execução $run publicou"
  origin="PASSOU|digest e commit conferidos no GitHub"
else
  printf '\nNão consegui consultar o GitHub. Abra https://github.com/%s/actions/runs/%s e confira:\n' "$repo" "$run"
  printf '  branch develop, execução verde, commit %s\n  digest do artefato %s\n' "$commit" "$digest"
  read -r -p "  Tudo igual? [s]im / [n]ão: " answer || answer=n
  case "$answer" in s | S) origin="PASSOU|conferido pela pessoa na página da execução" ;; *) stop "origem não confirmada no GitHub" ;; esac
fi

deb="$(find "$dir" -name 'Calango-*-linux-amd64.deb')"
version="$(dpkg-deb -f "$deb" Version 2>/dev/null)" || stop "o .deb não pôde ser lido"
line "- Pacote: $(basename "$deb"), versão $version"
line "- Versão instalada antes: $(installed || echo nenhuma)"
line "- Origem: commit $commit, execução $run, $digest"
line ""
line "| Item | Estado | Como |"
line "|---|---|---|"
result "Conteúdo e checksums do artefato" PASSOU "conferido pelo script"
result "Origem do artefato" "${origin%%|*}" "${origin#*|}"
case "$os" in Pop!_OS*) result "Pop!_OS real" PASSOU "$os" ;; *) result "Pop!_OS real" PENDENTE "sistema atual: $os" ;; esac

existed=no
[ -f "$data" ] && [ -n "$(installed)" ] && ! same_build && existed=yes
printf '\nInstale ou atualize em outro terminal:\n  sudo apt install "%s"\n' "$deb"
wait_for ""
auto "Pacote do artefato instalado" same_build
auto "Entrada de menu instalada" test -f /usr/share/applications/calango-desktop.desktop
if [ "$existed" = yes ]; then
  ask "Atualizar por cima sem perder dados" "Abra o app: agentes, conversas e rotinas de antes continuam lá?"
else
  result "Atualizar por cima sem perder dados" PENDENTE "não havia outra build instalada com dados; rode de novo com um pacote mais novo"
fi
ask "Abrir pelo menu" "Abra Calango Desktop pelo menu de aplicativos."
auto "Daemon responde em 127.0.0.1:7317" curl -fsS --max-time 5 http://127.0.0.1:7317/healthz
auto "Base e log do daemon criados" test -f "$data" -a -f "${XDG_CONFIG_HOME:-$HOME/.config}/Calango Desktop/logs/daemon.log"
ask "Cofre no keyring da sessão" "Salve uma credencial de teste, feche e abra o app: ela continua utilizável?"
ask "Bandeja" "O ícone aparece na bandeja e o menu dele funciona?"
ask "Atalho global" "O atalho abre a janela com outro app em foco?"
ask "Inicialização automática" "Ative a opção, saia da sessão e entre de novo: o app iniciou sozinho?"
ask "Recuperação da conversa" "Envie uma mensagem, reinicie o app e a sessão: a conversa voltou, sem mensagem ou ação repetida?"
ask "Rotina, histórico e custo" "Execute uma rotina e abra o histórico e o custo dela."
ask "Aprovação em destino controlado" "Aprove uma ação de teste: ela aconteceu uma única vez?"
ask "Negativa em destino controlado" "Negue uma ação de teste: nada aconteceu no destino?"
ask "Provedor real autorizado" "A execução usou conta e orçamento aprovados? Com provedor simulado, responda p."
ask "Catálogo de conectores (#289)" "Os estados vazio, carregando e erro aparecem, e nada é consultado antes do clique?"
ask "Guia pt-BR (#47)" "Os passos do guia funcionaram como escritos no pacote instalado?"

printf '\nRemova em outro terminal:\n  sudo apt remove calango-desktop\n'
wait_for ""
auto "Pacote removido" bash -c '! test -e /opt/Calango/calango-desktop'
auto "Dados mantidos após a remoção" test -f "$data"

line ""
line "Falhas: $failed. Pendências: $pending."
line ""
line "Este relatório é evidência para o gate; o aceite é decisão registrada dos mantenedores na #285."
printf '\nRelatório: %s (falhas: %s, pendências: %s)\n' "$report" "$failed" "$pending"
[ "$failed" -eq 0 ] && [ "$pending" -eq 0 ]
