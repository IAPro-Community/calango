#!/usr/bin/env bash
# Roda o E2E do desktop em um Xvfb: o Electron abre as janelas num display
# virtual, então nada aparece na sessão gráfica de quem está usando a máquina.
# Sem xvfb-run, cai para a sessão atual e avisa.
set -euo pipefail
cd "$(dirname "$0")/.."

if command -v xvfb-run >/dev/null 2>&1; then
  # WAYLAND_DISPLAY fica de fora: o Electron o prefere ao DISPLAY e voltaria
  # para o compositor da sessão real em vez do Xvfb.
  exec env -u WAYLAND_DISPLAY -u XAUTHORITY \
    xvfb-run -a --server-args="-screen 0 1440x900x24" \
    npm run test:e2e -w apps/desktop -- "$@"
fi

echo "xvfb-run não encontrado: o E2E vai abrir janelas na sessão gráfica atual." >&2
exec npm run test:e2e -w apps/desktop -- "$@"