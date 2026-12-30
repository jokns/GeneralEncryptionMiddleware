#!/usr/bin/env bash
# Run from gateway root with a separate, disposable test Redis on loopback.
set -euo pipefail
: "${TEST_REDIS_PORT:?point to an isolated test Redis}"
export SSP_ROOT="${SSP_ROOT:-$(cd ../SSPanel-Metron-Next && pwd)}"
test -f "$SSP_ROOT/vendor/autoload.php"
test -f tests/panel_fixture.php
work=$(mktemp -d)
root=$PWD
cleanup() {
  if [[ -n ${gateway_pid:-} ]]; then kill "$gateway_pid" 2>/dev/null || true; fi
  if [[ -n ${panel_pid:-} ]]; then kill "$panel_pid" 2>/dev/null || true; fi
  rm -f "$work/gateway" "$work/php.log" "$work/go.log"
  rmdir "$work"
}
trap cleanup EXIT
go build -o "$work/gateway" .
cd "$work"
ACCESS_LOCAL_TEST=1 php -S 127.0.0.1:18353 "$root/tests/panel_fixture.php" >php.log 2>&1 &
panel_pid=$!
env -i LISTEN_HOST=127.0.0.1 PORT=18354 AES_KEY=0123456789abcdef PATH_PREFIX=/gw \
  ACCESS_PANEL=ssp ACCESS_SITE=fixture ACCESS_GATEWAY=gateway ACCESS_KID=test \
  ACCESS_SECRET="$(printf '01%.0s' {1..32})" BACKEND_API_URL=http://127.0.0.1:18353/root \
  ./gateway >go.log 2>&1 &
gateway_pid=$!
sleep 1
kill -0 "$panel_pid" "$gateway_pid"
python3 "$root/tests/contract.py"
