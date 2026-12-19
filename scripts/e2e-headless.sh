#!/usr/bin/env bash
# Alias histórico. O wrapper recusa execução se não houver display virtual.
set -euo pipefail
exec bash "$(dirname "$0")/../apps/desktop/scripts/e2e-virtual.sh" "$@"
