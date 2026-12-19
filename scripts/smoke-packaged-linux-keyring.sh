#!/usr/bin/env bash
# Run only on a disposable Linux runner with a real Secret Service.
set +x
set -euo pipefail
umask 077
if [[ $(uname -s) != Linux || $EUID == 0 || ${CALANGO_RUN_PACKAGED_KEYRING_SMOKE:-} != 1 ]]; then
  echo 'This smoke requires explicit opt-in on a disposable non-root Linux runner.' >&2
  exit 2
fi
for cmd in python3 dpkg-deb timeout dbus-run-session gdbus gnome-keyring-daemon openssl; do
  command -v "$cmd" >/dev/null || { echo "Missing prerequisite: $cmd" >&2; exit 2; }
done

[[ $# == 1 && -f $1 ]] || { echo 'Expected the pinned Linux CI artifact ZIP.' >&2; exit 2; }
archive=$(realpath -- "$1")
helper=$(realpath -- "$(dirname -- "$0")/packaged-linux-keyring-smoke.py")
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
mkdir -m 700 "$tmp"/{home,config,cache,data,run} "$tmp/run/keyring"
if ! timeout --kill-after=5s 65s python3 -I "$helper" extract "$archive" "$tmp" >"$tmp/extract.log" 2>&1; then
  echo 'Could not verify and extract the pinned candidate.' >&2
  exit 1
fi

# Clean environment: no user bus, keyring state, display or injected vault keys.
if ! timeout --kill-after=5s 90s env -i PATH="$PATH" LANG=C HOME="$tmp/home" \
    XDG_CONFIG_HOME="$tmp/config" XDG_DATA_HOME="$tmp/data" XDG_CACHE_HOME="$tmp/cache" \
    XDG_RUNTIME_DIR="$tmp/run" \
    dbus-run-session -- bash -s -- "$tmp" "$helper" >"$tmp/session.log" 2>&1 <<'SESSION'
set -euo pipefail
umask 077
tmp=$1
# Secret Service receives a disposable random password on stdin only.
gnome-keyring-daemon --foreground --unlock --components=secrets \
  --control-directory="$tmp/run/keyring" \
  < <(openssl rand -hex 32 | tr -d '\n') >/dev/null 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || :; wait "$pid" 2>/dev/null || :' EXIT
bus_call() {
  timeout 1s gdbus call --session --dest org.freedesktop.DBus \
    --object-path /org/freedesktop/DBus --method "org.freedesktop.DBus.$1" "${@:2}"
}
ready=false
for ((i=0;i<25;i++)); do
  kill -0 "$pid" 2>/dev/null || exit 1
  if answer=$(bus_call NameHasOwner org.freedesktop.secrets) && [[ $answer == '(true,)' ]]; then
    ready=true
    break
  fi
  sleep 0.1
done
"$ready" || exit 1

assert_owned_service() {
  local reply unique uid process reply_pattern
  reply_pattern="^\\('(:[0-9]+\\.[0-9]+)',\\)$"
  reply=$(bus_call GetNameOwner org.freedesktop.secrets) || return 1
  [[ $reply =~ $reply_pattern ]] || return 1
  unique=${BASH_REMATCH[1]}
  uid=$(bus_call GetConnectionUnixUser "$unique") || return 1
  process=$(bus_call GetConnectionUnixProcessID "$unique") || return 1
  [[ $uid == "(uint32 $EUID,)" && $process == "(uint32 $pid,)" ]] || return 1
  [[ $(bus_call GetNameOwner org.freedesktop.secrets) == "$reply" ]]
}
assert_owned_service
python3 -I "$2" restart "$tmp/pkg/opt/Calango/resources/bin/calango" "$tmp"
assert_owned_service
SESSION
then
  echo 'Private Secret Service or vault test failed; diagnostics withheld.' >&2
  exit 1
fi

echo 'PASS: isolated native keyring recovered the packaged daemon token and vault marker metadata after daemon restart.'
