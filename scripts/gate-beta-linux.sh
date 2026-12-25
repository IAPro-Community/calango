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
if [ ! -f "$zip" ] || ! command -v unzip >/dev/null || ! command -v python3 >/dev/null; then
  echo "uso: $0 <artefato.zip> [relatorio.md] (requer unzip e python3)" >&2
  exit 2
fi
if [ -e "$report" ] && [ "$zip" -ef "$report" ]; then
  echo "O relatório não pode sobrescrever o ZIP." >&2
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
# Compare complete records regardless of their order. Preserve lookup errors,
# and never treat a missing/empty manifest as evidence.
canonical_manifest() {
  local manifest
  manifest="$("$@")" || return 1
  [ -n "$manifest" ] || return 1
  printf '%s\n' "$manifest" | LC_ALL=C sort
}

installed_manifest() { canonical_manifest dpkg-query --control-show calango-desktop md5sums 2>/dev/null; }

# A mesma versão pode ter builds diferentes. O estado, a versão e o registro
# de md5sums precisam coincidir; isso não comprova os arquivos no disco.
same_build() {
  local status manifest
  status="$(installed)" && [ "$status" = "install ok installed $version" ] &&
    manifest="$(installed_manifest)" && [ -n "$manifest" ] && [ "$manifest" = "$candidate_manifest" ]
}

# dpkg --verify só verifica arquivos com checksums registrados. Qualquer
# saída (inclusive stderr) ou erro torna essa conferência não demonstrada.
verify_recorded_files() {
  local output="$work/dpkg-verify.txt"
  dpkg --verify calango-desktop >"$output" 2>&1 && [ ! -s "$output" ]
}

stop() { # motivo
  line ""
  line "Interrompido antes da instalação: $1"
  printf '\nINTERROMPIDO: %s\nNão instale este pacote. Relatório: %s\n' "$1" "$report" >&2
  exit 1
}
# Inspect only the archive index and the bounded ORIGEM.txt before trusting the ZIP.
# Directory entries are optional, but every file must match this artifact's allowlist.
zip_origin() {
  python3 - "$1" <<'PY'
import re
import stat
import sys
import zipfile

release = "apps/desktop/release/"
origin = release + "ORIGEM.txt"
fixed = {origin, release + "SHA256SUMS", "DEV/PACOTE_DESKTOP_LINUX_MACOS.md"}
directories = {"apps/", "apps/desktop/", release, "DEV/"}
deb = re.compile(re.escape(release) + r"Calango-[0-9A-Za-z.+~-]+-linux-amd64\.deb")
appimage = re.compile(re.escape(release) + r"Calango-[0-9A-Za-z.+~-]+-linux-x86_64\.AppImage")
limit = 1024

try:
    with zipfile.ZipFile(sys.argv[1]) as archive:
        entries = archive.infolist()
        if len(entries) < 5 or len(entries) > 9:
            raise ValueError("unexpected entry count")
        seen = set()
        files = set()
        for entry in entries:
            name = entry.filename
            if entry.orig_filename != name or name in seen or entry.flag_bits & 1:
                raise ValueError("invalid, duplicate or encrypted entry")
            seen.add(name)
            if entry.compress_type not in (zipfile.ZIP_STORED, zipfile.ZIP_DEFLATED):
                raise ValueError("unexpected compression method")
            kind = stat.S_IFMT(entry.external_attr >> 16) if entry.create_system == 3 else 0
            if entry.is_dir():
                if name not in directories or kind not in (0, stat.S_IFDIR) or entry.file_size != 0:
                    raise ValueError("unexpected directory")
            else:
                if kind not in (0, stat.S_IFREG):
                    raise ValueError("non-regular entry")
                files.add(name)
        if len(files) != 5 or not fixed <= files:
            raise ValueError("missing or unexpected file")
        packages = files - fixed
        if sum(deb.fullmatch(name) is not None for name in packages) != 1:
            raise ValueError("unexpected deb")
        if sum(appimage.fullmatch(name) is not None for name in packages) != 1:
            raise ValueError("unexpected AppImage")
        entry = archive.getinfo(origin)
        if entry.file_size > limit or entry.compress_size > 2 * limit:
            raise ValueError("ORIGEM.txt too large")
        with archive.open(entry) as metadata:
            raw = metadata.read(limit + 1)
        if len(raw) != entry.file_size or len(raw) > limit:
            raise ValueError("invalid ORIGEM.txt size")
        match = re.fullmatch(rb"commit ([0-9a-f]{40})\nrun ([0-9]{1,20})\n", raw)
        if match is None:
            raise ValueError("invalid ORIGEM.txt")
        print(match[1].decode("ascii"), match[2].decode("ascii"))
except (OSError, ValueError, RuntimeError, NotImplementedError, zipfile.BadZipFile):
    sys.exit(1)
PY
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

# Use one private snapshot for metadata, digest and later extraction; the original may change.
cp -- "$zip" "$work/artifact.zip" || stop "o zip não pôde ser copiado"
zip="$work/artifact.zip"
metadata="$(zip_origin "$zip" 2>/dev/null)" || stop "o zip não tem exatamente os caminhos e ORIGEM.txt esperados"
read -r commit run <<<"$metadata" || stop "ORIGEM.txt sem commit ou execução"

# Os hashes de dentro do zip não provam de onde ele veio; quem prova é o registro do GitHub.
digest_value="$(sha256sum -- "$zip" | cut -d' ' -f1)" || stop "não foi possível calcular o digest do zip"
[[ "$digest_value" =~ ^[0-9a-f]{64}$ ]] || stop "digest do zip inválido"
digest="sha256:$digest_value"
query_run='[.head_sha, .head_branch, .event, .path, .conclusion] | join(" ")'
query_digest=".artifacts[] | select(.name == \"$artifact\") | .digest"
run_verified=no
digest_verified=no
if remote_run="$(gh api "repos/$repo/actions/runs/$run" --jq "$query_run" 2>/dev/null)"; then
  [ "$remote_run" = "$commit develop push .github/workflows/ci.yml success" ] ||
    stop "a execução $run não é uma CI verde da develop no commit $commit"
  run_verified=yes
fi
if remote_digest="$(gh api "repos/$repo/actions/runs/$run/artifacts" --jq "$query_digest" 2>/dev/null)"; then
  [ "$remote_digest" = "$digest" ] || stop "o zip não é o que a execução $run publicou"
  digest_verified=yes
fi
if [ "$run_verified" = yes ] && [ "$digest_verified" = yes ]; then
  origin="PASSOU|digest e commit conferidos no GitHub"
else
  printf '\nNão consegui consultar o GitHub (a origem não foi verificada automaticamente). Abra https://github.com/%s/actions/runs/%s e confira:\n' "$repo" "$run"
  printf '  branch develop, execução verde, commit %s\n  digest do artefato %s\n' "$commit" "$digest"
  read -r -p "  Tudo igual? [s]im / [n]ão: " answer || answer=n
  case "$answer" in s | S) origin="PASSOU|verificação declarada pela pessoa na página da execução (não automática)" ;; *) stop "origem não confirmada no GitHub" ;; esac
fi

# Only after independent digest verification (or explicit manual confirmation) may the ZIP expand.
unzip -q "$zip" -d "$work" 2>/dev/null || stop "o zip não pôde ser aberto"
exact_contents || stop "o artefato não tem exatamente um .deb, um AppImage, ORIGEM.txt e SHA256SUMS"
(cd "$dir" && sha256sum --check --strict --status SHA256SUMS) || stop "checksum divergente"

deb="$(find "$dir" -name 'Calango-*-linux-amd64.deb')"
version="$(dpkg-deb -f "$deb" Version 2>/dev/null)" || stop "o .deb não pôde ser lido"
[ -n "$version" ] || stop "o .deb não contém uma versão"
candidate_manifest="$(canonical_manifest dpkg-deb -I "$deb" md5sums 2>/dev/null)" ||
  stop "md5sums do .deb ausente, ilegível ou vazio"
before_status="$(installed)" || before_status=""
line "- Pacote: $(basename "$deb"), versão $version"
line "- Estado dpkg antes: ${before_status:-indisponível}"
line "- Origem: commit $commit, execução $run, $digest"
line ""
line "| Item | Estado | Como |"
line "|---|---|---|"
result "Conteúdo e checksums do artefato" PASSOU "conferido pelo script"
result "Origem do artefato" "${origin%%|*}" "${origin#*|}"
case "$os" in Pop!_OS*) result "Pop!_OS real" PASSOU "$os" ;; *) result "Pop!_OS real" PENDENTE "sistema atual: $os" ;; esac

previous_build=no
previous_reason="não havia outra build instalada e conferida com dados"
if [ ! -f "$data" ]; then
  previous_reason="não havia base de dados antes"
elif ! [[ "$before_status" =~ ^install\ ok\ installed\ [^[:space:]]+$ ]]; then
  previous_reason="o estado dpkg anterior não era install ok installed"
elif ! before_manifest="$(installed_manifest)" || [ -z "$before_manifest" ]; then
  previous_reason="o manifesto da versão anterior não pôde ser conferido"
elif [ "$before_manifest" = "$candidate_manifest" ]; then
  previous_reason="o manifesto anterior é igual ao do candidato; outra build não demonstrada"
elif ! verify_recorded_files; then
  previous_reason="a verificação local dos arquivos da build anterior falhou"
else
  previous_build=yes
fi

printf '\nInstale ou atualize em outro terminal:\n  sudo apt install "%s"\n' "$deb"
wait_for ""
candidate_verified=no
if same_build; then
  result "Estado, versão e manifesto do pacote instalado" PASSOU "registro dpkg coincide com o candidato"
  if verify_recorded_files; then
    result "Arquivos com MD5 registrado (dpkg --verify)" PASSOU "sem diagnóstico; somente arquivos cobertos pelo dpkg"
    candidate_verified=yes
  else
    result "Arquivos com MD5 registrado (dpkg --verify)" FALHOU "verificação falhou ou produziu diagnóstico"
  fi
else
  result "Estado, versão e manifesto do pacote instalado" FALHOU "estado, versão ou manifesto não coincidem com o candidato"
  result "Arquivos com MD5 registrado (dpkg --verify)" PENDENTE "registro do candidato não confirmado"
fi
auto "Entrada de menu instalada" test -f /usr/share/applications/calango-desktop.desktop
if [ "$previous_build" != yes ]; then
  result "Atualizar por cima sem perder dados" PENDENTE "$previous_reason"
elif [ "$candidate_verified" != yes ]; then
  result "Atualizar por cima sem perder dados" PENDENTE "pacote candidato não confirmado no disco"
elif [ ! -f "$data" ]; then
  result "Atualizar por cima sem perder dados" FALHOU "base de dados anterior não encontrada após a instalação"
else
  ask "Atualizar por cima sem perder dados" "Abra o app: agentes, conversas e rotinas de antes continuam lá?"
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
