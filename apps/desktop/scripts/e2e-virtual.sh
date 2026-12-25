#!/usr/bin/env bash
# Única entrada pública: nunca reutilizar a sessão de quem está usando o computador.
set -euo pipefail
cd "$(dirname "$0")/.."
if ! command -v xvfb-run >/dev/null || ! command -v Xvfb >/dev/null || ! command -v xauth >/dev/null; then
  echo 'E2E cancelado: Xvfb, xvfb-run e xauth são obrigatórios. Nenhuma janela foi aberta.' >&2
  exit 1
fi
if ! command -v flock >/dev/null; then
  echo 'E2E cancelado: flock é obrigatório para reservar a porta de teste. Nenhuma janela foi aberta.' >&2
  exit 1
fi
runtime=$(mktemp -d)
trap 'rm -rf -- "$runtime"' EXIT
command -p env -u DISPLAY -u WAYLAND_DISPLAY -u XAUTHORITY XDG_RUNTIME_DIR="$runtime" \
  XDG_SESSION_TYPE=x11 ELECTRON_OZONE_PLATFORM_HINT=x11 \
  xvfb-run -a --server-args="-screen 0 1440x900x24 -nolisten tcp" \
  bash -c 'export CALANGO_E2E_VIRTUAL_DISPLAY="$DISPLAY"; exec npm exec --offline -- playwright test "$@"' _ "$@"
