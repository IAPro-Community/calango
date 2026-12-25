#!/usr/bin/env bash
# Roteiro assistido do gate do beta Linux (#285), para rodar no Pop!_OS real.
# Uso: bash scripts/gate-beta-linux.sh <pasta do artefato> [relatorio.md]
#   A pasta é o artefato da CI descompactado: .deb, AppImage, SHA256SUMS e ORIGEM.txt.
# O script confere o que a máquina pode provar e pergunta o que só a pessoa vê. Não instala,
# não usa sudo, não lê conteúdo do Calango e não envia nada. O relatório fica no computador;
# revise antes de publicar. Resposta sem demonstração deve ser "n" ou "p" (pendente).
set -uo pipefail
dir="${1:-}"
report="${2:-gate-beta-linux-$(date +%Y%m%d-%H%M).md}"
if [ ! -f "$dir/SHA256SUMS" ]; then
  echo "uso: $0 <pasta do artefato com SHA256SUMS> [relatorio.md]" >&2
  exit 2
fi
deb="$(find "$dir" -maxdepth 1 -name 'Calango-*-linux-amd64.deb' | head -1)"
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

os="$(. /etc/os-release && echo "$PRETTY_NAME")"
version="$(dpkg-deb -f "$deb" Version 2>/dev/null)"
: >"$report" || exit 2
line "# Gate do beta Linux (#285)"
line ""
line "- Data: $(date +%Y-%m-%d)"
line "- Sistema: $os, kernel $(uname -r), $(uname -m)"
line "- Sessão: ${XDG_CURRENT_DESKTOP:-desconhecida}, ${XDG_SESSION_TYPE:-desconhecida}"
line "- Pacote: $(basename "$deb"), versão ${version:-desconhecida}"
line "- Versão instalada antes: $(installed || echo nenhuma)"
line "- Origem: $(tr '\n' ' ' <"$dir/ORIGEM.txt" 2>/dev/null || echo 'desconhecida: artefato sem ORIGEM.txt')"
line ""
line "| Item | Estado | Como |"
line "|---|---|---|"

case "$os" in Pop!_OS*) result "Pop!_OS real" PASSOU "$os" ;; *) result "Pop!_OS real" PENDENTE "sistema atual: $os" ;; esac
auto "Checksums do artefato" bash -c 'cd "$1" && sha256sum --check --strict SHA256SUMS' _ "$dir"

existed=no
[ -f "$data" ] && existed=yes
printf '\nInstale ou atualize em outro terminal:\n  sudo apt install "%s"\n' "$(realpath "$deb")"
wait_for ""
auto "Versão do artefato instalada" test "$(installed)" = "install ok installed $version"
auto "Entrada de menu instalada" test -f /usr/share/applications/calango-desktop.desktop
if [ "$existed" = yes ]; then
  ask "Atualizar por cima sem perder dados" "Abra o app: agentes, conversas e rotinas de antes continuam lá?"
else
  result "Atualizar por cima sem perder dados" PENDENTE "não havia versão anterior; rode de novo com um pacote mais novo"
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
