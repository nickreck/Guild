#!/usr/bin/env bash
# Checks scripts/commission-lab.sh without a real guild, a login or the network:
#
#   scripts/commission-lab/test-commission-lab.sh
#
# A stand-in claude is signed in only on its real config, as the owner's is. A stand-in guild
# keeps its work items in a file, and every commission it starts is done at once having cost $6. "run" must then stop launching at
# the $15 budget, stop its daemon and leave no process behind; "down" must refuse every folder
# "run" did not make and delete only the one it did. The first failed check stops the run.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
script="$here/../commission-lab.sh"
tmp=$(mktemp -d)
trap '/bin/rm -rf "$tmp"' EXIT

fail() { echo "FAIL: $*" >&2; exit 1; }
pass() { echo "ok   $*"; }

mkdir -p "$tmp/bin" "$tmp/home" "$tmp/labs"
cat > "$tmp/bin/claude" <<'STUB'
#!/bin/sh
[ "$1" = auth ] || exit 0
if [ -n "${CLAUDE_CONFIG_DIR:-}" ]; then echo '{"loggedIn": false}'; else echo '{"loggedIn": true}'; fi
STUB
cat > "$tmp/guild" <<'STUB'
#!/bin/sh
state="$GUILD_HOME/launched"
case "$1 $2" in
"daemon "*) echo $$ > "$GUILD_HOME/daemon.pid"; while :; do sleep 0.1; done;;
"quit "*) kill "$(cat "$GUILD_HOME/daemon.pid")";;
"work ls")
  printf '{"work":['
  sep=
  if [ -f "$state" ]; then
    while read -r n; do
      printf '%s{"id":"w%s","phase":"done","needs_you":0,"cost_micros":6000000}' "$sep" "$n"; sep=,
    done < "$state"
  fi
  printf ']}\n';;
"work new") n=$(( $( [ -f "$state" ] && wc -l < "$state" || echo 0) + 1 )); echo "$n" >> "$state";;
esac
STUB
chmod +x "$tmp/bin/claude" "$tmp/guild"

# run_lab runs the lab on the stand-ins and prints its output.
run_lab() {
  HOME="$tmp/home" PATH="$tmp/bin:$PATH" COMMISSION_LAB_PARENT="$tmp/labs" COMMISSION_LAB_GUILD="$tmp/guild" \
    COMMISSION_LAB_POLL=0.2 "$script" run
}

out=$(run_lab) || fail "run exited $? ($out)"
lab=$(printf '%s\n' "$out" | sed -n 's/^LAB=\([^ ]*\) .*/\1/p' | head -1)
[ -d "$lab" ] && [ -f "$lab/.commission-lab" ] || fail "run did not leave a marked lab ($out)"
grep -q '^LAB=.* claude config: real$' <<<"$out" || fail "run did not say which claude config ran ($out)"
pass "run makes a marked lab and says which claude config ran"

grep -q '^budget stop: \$24 spent; launching no more (4 of 12 launched)$' <<<"$out" ||
  fail "no budget stop ($out)"
[ "$(wc -l < "$lab/h/launched")" -eq 4 ] || fail "launched $(wc -l < "$lab/h/launched") commissions, want 4"
grep -qx 'launched: lab R1 preset#1 cfg=real' <<<"$out" || fail "unexpected title ($out)"
pass "run launches at most 4 at once and none once \$15 is spent"

ps -axE -o command= | grep -F "GUILD_HOME=$lab/h" | grep -v grep && fail "processes left under $lab"
grep -qx '  none' <<<"$out" || fail "run did not show that no process is left ($out)"
pass "run stops its daemon and leaves no process behind"

# down_refuses NAME LAB: down exits 2.
down_refuses() {
  local rc=0
  "$script" down "$2" >"$tmp/out" 2>&1 || rc=$?
  [ "$rc" -eq 2 ] || fail "$1: down exited $rc, want 2 ($(cat "$tmp/out"))"
}
mkdir -p "$tmp/labs/not-lab"; echo keep > "$tmp/labs/not-lab/sentinel"
down_refuses "not a lab" "$tmp/labs/not-lab"
[ -f "$tmp/labs/not-lab/sentinel" ] || fail "not a lab: the sentinel file is gone"
down_refuses "relative" "labs/x"
down_refuses "root" "/"
down_refuses "empty" ""
pass "down refuses a folder run did not make, a relative path, / and nothing"

"$script" down "$lab/" || fail "down exited $?"
[ ! -e "$lab" ] || fail "down left $lab"
[ -f "$tmp/labs/not-lab/sentinel" ] || fail "down deleted a sibling folder"
"$script" down "$lab" || fail "down of a missing lab exited $?"
pass "down deletes its own lab only, and a missing lab is nothing to do"
echo "all checks passed"
