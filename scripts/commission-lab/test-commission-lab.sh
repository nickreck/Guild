#!/usr/bin/env bash
# Checks scripts/commission-lab.sh without a real guild, a login or the network:
#
#   scripts/commission-lab/test-commission-lab.sh
#
# A stand-in claude is signed in only on its real config, as the owner's is. A stand-in guild
# keeps its work items in files of its GUILD_HOME: every commission it starts is done at once
# having cost $6 (or what $GUILD_HOME/cost says). "run" must then stop launching at the $15
# budget, give each commission its own repo, stop its daemon, leave no process behind, count what
# an earlier run in the same lab spent, and never let a lab hold more than 12 work items, smoke
# included. A second stand-in (guild-hang) never finishes a commission and pauses the first at its
# cap: "run" must cancel that one, cancel the rest at its hard stop and exit. "run" and "down"
# must refuse every folder "run" did not make, and "down" must delete only the one it did. The
# first failed check stops the run; the checks that read ps are skipped, with a note, where ps is
# refused.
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
cat > "$tmp/stub-body" <<'STUB'
state="$GUILD_HOME/launched"
cancelled="$GUILD_HOME/cancelled"
touch "$state" "$cancelled"
cost=$(cat "$GUILD_HOME/cost" 2>/dev/null || echo 6000000)
# item N prints work item wN: done; or, for guild-hang, implementing with w1 paused at its cap,
# and cancelled once "work cancel" named it.
item() {
  phase=done paused=false
  if [ "$hang" = 1 ]; then
    phase=implementing
    [ "$1" != 1 ] || paused=true
  fi
  if grep -qx "w$1" "$cancelled"; then phase=cancelled paused=false; fi
  printf '{"id":"w%s","phase":"%s","paused":%s,"needs_you":0,"cost_micros":%s}' "$1" "$phase" "$paused" "$cost"
}
case "$1 $2" in
"daemon "*) echo $$ > "$GUILD_HOME/daemon.pid"; while :; do sleep 0.1; done;;
"quit "*) kill "$(cat "$GUILD_HOME/daemon.pid")";;
"work ls")
  printf '{"work":['
  sep=
  while read -r n; do printf '%s' "$sep"; item "$n"; sep=,; done < "$state"
  printf ']}\n';;
"work new") echo $(($(wc -l < "$state") + 1)) >> "$state";;
"work cancel") echo "$3" >> "$cancelled";;
esac
STUB
for stub in guild:0 guild-hang:1; do
  { printf '#!/bin/sh\nhang=%s\n' "${stub#*:}"; cat "$tmp/stub-body"; } > "$tmp/${stub%:*}"
  chmod +x "$tmp/${stub%:*}"
done
chmod +x "$tmp/bin/claude"

# has_ps: ps runs here; the checks that read it are skipped, with a note, where it is refused.
has_ps() { ps -ax -o pid= >/dev/null 2>&1; }

# lab_cmd COMMAND [LAB] runs the lab on the stand-ins (COMMISSION_LAB_GUILD may name another).
lab_cmd() {
  HOME="$tmp/home" PATH="$tmp/bin:$PATH" COMMISSION_LAB_PARENT="$tmp/labs" \
    COMMISSION_LAB_GUILD="${COMMISSION_LAB_GUILD:-$tmp/guild}" COMMISSION_LAB_POLL=0.2 "$script" "$@"
}
run_lab() { lab_cmd run "$@"; }
launched() { wc -l < "$1/h/launched" | tr -d ' '; }

out=$(run_lab) || fail "run exited $? ($out)"
lab=$(printf '%s\n' "$out" | sed -n 's/^LAB=\([^ ]*\) .*/\1/p' | head -1)
[ -d "$lab" ] && [ -f "$lab/.commission-lab" ] || fail "run did not leave a marked lab ($out)"
grep -q '^LAB=.* claude config: real$' <<<"$out" || fail "run did not say which claude config ran ($out)"
pass "run makes a marked lab and says which claude config ran"

grep -q '^budget stop: \$24 spent; launching no more (4 of 12 launched)$' <<<"$out" ||
  fail "no budget stop ($out)"
[ "$(wc -l < "$lab/h/launched")" -eq 4 ] || fail "launched $(wc -l < "$lab/h/launched") commissions, want 4"
grep -qx 'launched: lab R1 preset#1 cfg=real repo=own' <<<"$out" || fail "unexpected title ($out)"
[ "$(git -C "$lab/code/r2-preset-1" log --format=%s)" = "Initial commit" ] || fail "R2 preset#1 got no repo of its own"
pass "run launches at most 4 at once, each on its own repo, and none once \$15 is spent"

if has_ps; then
  ps -axE -o command= | grep -F "GUILD_HOME=$lab/h" | grep -v grep && fail "processes left under $lab"
  grep -qx '  none' <<<"$out" || fail "run did not show that no process is left ($out)"
  pass "run stops its daemon and leaves no process behind"
else
  echo "skip run stops its daemon and leaves no process behind: ps is refused here"
fi

again=$(run_lab "$lab") || fail "run again exited $? ($again)"
grep -qx 'limit: the lab already holds 4 work items of 12; launching at most 8' <<<"$again" ||
  fail "a second run did not count the first run's work items ($again)"
grep -q '^budget stop: \$24 spent; launching no more (0 of 8 launched)$' <<<"$again" ||
  fail "a second run did not count the first run's spend ($again)"
pass "a second run in the same lab counts what the first spent and launched"

echo 0 > "$lab/h/cost"
again=$(run_lab "$lab") || fail "a third run exited $? ($again)"
[ "$(launched "$lab")" -eq 12 ] || fail "the lab holds $(launched "$lab") work items, want 12 ($again)"
[ "$(git -C "$lab/code/r1-preset-1-2" log --format=%s)" = "Initial commit" ] ||
  fail "a later run did not get a fresh repo for a name an earlier run took ($again)"
for cmd in run smoke; do
  full=$(lab_cmd "$cmd" "$lab") || fail "$cmd in a full lab exited $? ($full)"
  grep -qx 'limit: the lab already holds 12 work items of 12; launching none' <<<"$full" ||
    fail "$cmd in a full lab did not refuse to launch ($full)"
done
[ "$(launched "$lab")" -eq 12 ] || fail "a full lab got $(launched "$lab") work items, want 12"
pass "a lab never holds more than 12 work items, smoke included"

COMMISSION_LAB_GUILD="$tmp/guild-hang" COMMISSION_LAB_DEADLINE_SEC=2 lab_cmd run >"$tmp/hang.out" 2>&1 &
hang_pid=$!
for _ in $(seq 1 300); do kill -0 "$hang_pid" 2>/dev/null || break; sleep 0.1; done
if kill -0 "$hang_pid" 2>/dev/null; then kill "$hang_pid"; fail "run did not stop at its deadline ($(cat "$tmp/hang.out"))"; fi
wait "$hang_pid" || fail "run with a commission that never finishes exited $? ($(cat "$tmp/hang.out"))"
hang_lab=$(sed -n 's/^LAB=\([^ ]*\) .*/\1/p' "$tmp/hang.out" | head -1)
grep -qx 'cancelling w1: paused (cost cap)' "$tmp/hang.out" || fail "the paused commission was not cancelled ($(cat "$tmp/hang.out"))"
grep -qx 'hard stop: 2s; cancelling the open commissions' "$tmp/hang.out" || fail "no hard stop ($(cat "$tmp/hang.out"))"
grep -qx w2 "$hang_lab/h/cancelled" || fail "the never-finishing w2 was not cancelled"
[ "$(sort -u "$hang_lab/h/cancelled" | wc -l)" -eq "$(launched "$hang_lab")" ] ||
  fail "not every launched commission was cancelled: $(tr '\n' ' ' < "$hang_lab/h/cancelled")"
pass "run cancels a commission paused at its cap, cancels the rest at its hard stop and exits"

rc=0
run_lab "$tmp/home" >"$tmp/out" 2>&1 || rc=$?
[ "$rc" -eq 2 ] || fail "run in a folder it did not make exited $rc, want 2 ($(cat "$tmp/out"))"
[ ! -e "$tmp/home/h" ] || fail "run in a folder it did not make wrote to it"
pass "run refuses a folder it did not make"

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
"$script" down "$hang_lab" || fail "down of the second lab exited $?"
pass "down deletes its own lab only, and a missing lab is nothing to do"
echo "all checks passed"
