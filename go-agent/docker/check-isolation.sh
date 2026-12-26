#!/bin/sh
# Run only on a disposable Linux Docker host. Never mount node data or use
# host networking. No panel or Telegram connection is required.
set -eu
image=${1:?usage: check-isolation.sh local-image}
start() {
  docker run --pull=never --network none --rm -d "$@" \
    -e NATR_AGENT_ADDR=https://127.0.0.1:1 -e NATR_AGENT_SECRET=isolated-test \
    "$image"
}
id=$(start --cap-add NET_ADMIN)
trap 'docker rm -f "$id" >/dev/null 2>&1 || true' EXIT
sleep 3
docker exec "$id" sh -eu -c '
  check() {
    f=/proc/$1/status
    test "$(awk "/^Uid:/{print \$2}" "$f")" = "$(id -u "$2")"
    test "$(awk "/^CapEff:/{print \$2}" "$f")" = "$3"
    test "$(awk "/^CapPrm:/{print \$2}" "$f")" = "$3"
    test "$(awk "/^NoNewPrivs:/{print \$2}" "$f")" = 1
  }
  check 1 natr-agent 0000000000000000
  for pid in $(cat /proc/1/task/*/children); do
    case "$(tr "\000" " " < "/proc/$pid/cmdline")" in
      *"-role realm"*) check "$pid" natr-realm 0000000000000000; realm=ok ;;
      *"-role meter"*) check "$pid" natr-meter 0000000000001000; meter=ok ;;
    esac
  done
  test "$realm" = ok && test "$meter" = ok
'
docker exec -u natr-agent "$id" sh -ec 'test -r config.json && test ! -w config.json && test ! -w /usr/local/bin/natr-agent'
for user in natr-meter natr-realm; do
  docker exec -u "$user" "$id" sh -ec 'test ! -r config.json && test ! -w /usr/local/share/natr-agent/realm'
done
docker rm -f "$id" >/dev/null
id=$(start)
sleep 3
if docker inspect --format '{{.State.Running}}' "$id" 2>/dev/null | grep -qx true; then
  echo "agent started without NET_ADMIN" >&2
  exit 1
fi
echo "NATR process isolation checks passed"
