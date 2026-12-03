#!/usr/bin/env bash
# Starts a new workspace with the permission demo, loads the passages of
# plans/, and runs hybrid searches (vector plus keywords) as alice, bob and
# carol. Then it reads, from the OpenSearch request slow log, the two request
# bodies that OpenSearch got for alice and bob, and shows how they differ. The
# script checks the answers itself, and deletes the stack at the end unless
# KEEP=1.
#
# Usage: ./run.sh
# Environment: OPENARCH (the CLI binary), PORT (the OpenArch port of the new
# workspace, default 18091), KEEP=1 (keep the stack running).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
port=${PORT:-18091}
openarch=$(command -v "${OPENARCH:-openarch}") || { echo "openarch not found; set OPENARCH to the binary" >&2; exit 3; }
command -v python3 >/dev/null || { echo "python3 not found" >&2; exit 3; }
docker model status >/dev/null 2>&1 || { echo "Docker Model Runner is not running: enable it in Docker Desktop" >&2; exit 3; }
docker model inspect ai/mxbai-embed-large >/dev/null 2>&1 || { echo "model ai/mxbai-embed-large not found; pull it with: docker model pull ai/mxbai-embed-large" >&2; exit 3; }
tmp=$(mktemp -d)
# Compose names the project after the folder, so the name must be unique.
name=openarch-hybrid-$$
ws=$tmp/$name
# The demo never touches the saved contexts or the OS credential store.
export OPENARCH_CONFIG_DIR=$tmp/config OPENARCH_CREDENTIAL_STORE=file
export PATH="$(dirname "$openarch"):$PATH"
cleanup() {
	if [ "${KEEP:-}" = 1 ]; then
		echo "== kept: workspace $ws, contexts $name-alice, $name-bob, $name-carol"
		echo "   export OPENARCH_CONFIG_DIR=$tmp/config OPENARCH_CREDENTIAL_STORE=file"
		echo "   delete it with: openarch clean --dir $ws --yes"
		return
	fi
	if [ -f "$ws/openarch.yaml" ]; then
		echo "== clean"
		openarch clean --dir "$ws" --yes >/dev/null 2>&1 || echo "clean failed; run: openarch clean --dir $ws --yes" >&2
	fi
}
trap cleanup EXIT

echo "== demo workspace on port $port"
openarch init --dir "$ws" --context-name "$name" --port "$port" --non-interactive >/dev/null
openarch demo users --dir "$ws" >/dev/null
openarch up --dir "$ws" >"$tmp/up.log" 2>&1 || { cat "$tmp/up.log" >&2; exit 1; }
# The demo makes the folders and their access entries. The load puts each
# document in one of them, so the document gets the access of its folder.
openarch demo load --dir "$ws" >/dev/null
echo "== load"
openarch load "$here/plans/" --dir "$ws" 2>/dev/null

# OpenSearch logs the body of every search request that takes at least the
# threshold. 0 ms logs all of them. The app user of the workspace may change
# this cluster setting; the password never leaves the container.
os=$(docker ps -q --filter "label=com.docker.compose.project=$name" --filter "label=com.docker.compose.service=opensearch")
[ -n "$os" ] || { echo "OpenSearch container not found" >&2; exit 1; }
docker exec "$os" sh -c 'printf "user = \"openarch:%s\"\n" "$(cat /run/secrets/opensearch_app_password)" |
	curl -fsS -K - -X PUT http://localhost:9200/_cluster/settings -H "Content-Type: application/json" \
	-d "{\"transient\":{\"cluster.search.request.slowlog.threshold.trace\":\"0ms\",\"cluster.search.request.slowlog.level\":\"TRACE\"}}"' >/dev/null

# hits <user> <question> [keywords]: the passages that this user gets, one per line.
hits() {
	local kw=()
	[ -n "${3:-}" ] && kw=(--keywords "$3")
	openarch query --semantic "$2" "${kw[@]}" --context "$name-$1" --limit 10 --output json |
		python3 -I -c 'import json,sys; [print(h["text"]) for h in json.load(sys.stdin)["hits"]]'
}
# The vectors become searchable about a second after the load.
for _ in $(seq 1 30); do
	[ -n "$(hits carol "help desk")" ] && break
	sleep 1
done
fail=0

echo
echo "== same hybrid query, three users: --semantic \"docking stations for the new hires\" --keywords 2303"
q="docking stations for the new hires"
for u in alice bob carol; do
	got=$(hits "$u" "$q" 2303)
	echo "$u: $(echo "$got" | head -1 | cut -c1-90)"
	case $u in
	alice) want="REQ-2303"; never="Purchase order" ;;
	bob) want="PO-48236"; never="Equipment request" ;;
	carol) want="Help desk note"; never="request REQ-\|Purchase order" ;;
	esac
	echo "$got" | head -1 | grep -q -- "$want" || { echo "FAIL: the first passage for $u does not have \"$want\"" >&2; fail=1; }
	if echo "$got" | grep -q -- "$never"; then echo "FAIL: $u got a passage it may not read" >&2; fail=1; fi
done

echo
echo "== bob: \"Which purchase order pays for REQ-<n>?\", is the right purchase order first?"
# code of the equipment request = purchase order that pays for it
pairs="2291=PO-48213 2294=PO-48219 2296=PO-48224 2301=PO-48231 2303=PO-48236 2307=PO-48240 2310=PO-48247 2315=PO-48252"
v=0 h1=0 h2=0
for p in $pairs; do
	n=${p%%=*} po=${p#*=} q="Which purchase order pays for REQ-$n?"
	hits bob "$q" | head -1 | grep -q -- "$po" && v=$((v + 1))
	hits bob "$q" "REQ-$n" | head -1 | grep -q -- "$po" && h1=$((h1 + 1))
	hits bob "$q" "$n" | head -1 | grep -q -- "$po" && h2=$((h2 + 1))
done
echo "vector only:                       $v of 8"
echo "hybrid, --keywords \"REQ-<n>\":      $h1 of 8   (\"req\" is in every passage)"
echo "hybrid, --keywords \"<n>\":          $h2 of 8"
[ "$h2" -eq 8 ] || { echo "FAIL: hybrid search with the number did not find every purchase order" >&2; fail=1; }

echo
echo "== the two request bodies that OpenSearch got for alice and bob (same query)"
hits alice "$q" "$n" >/dev/null
hits bob "$q" "$n" >/dev/null
sleep 1
docker logs "$os" 2>&1 | python3 -I "$here/bodies.py" --diff || fail=1

echo
if [ "$fail" -ne 0 ]; then
	echo "FAIL"
	exit 1
fi
echo "PASS: one hybrid query, a different answer for each user, and the bodies differ only in the principals. CLI for OpenArch $(openarch version | sed -n '1s/^openarch //p'), Hyland OpenArch $(sed -n 's/^version: *//p' "$ws/openarch.yaml")."
