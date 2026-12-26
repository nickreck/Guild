#!/usr/bin/env bash
# Runs small Haiku commissions on a throwaway guild, to measure how much a commission's cost and
# time vary from run to run (docs/commission-study/sandbox.md).
#
#   scripts/commission-lab.sh smoke [LAB]  one commission (R1, preset), to check the environment
#   scripts/commission-lab.sh run [LAB]    every arm of scripts/commission-lab/arms.txt, 3 times each
#   scripts/commission-lab.sh down LAB     stops what is left of a lab and deletes its folder
#
# smoke and run make a new folder LAB=$(mktemp -d /tmp/cl.XXXXXX) (COMMISSION_LAB_PARENT changes
# /tmp), or run again in a LAB they made earlier, so one snapshot holds both runs. The guild home
# is $LAB/h and the binary $LAB/bin/guild; each commission gets its own copy of the fixture repo
# in $LAB/code (commissions sharing a repo see each other as overlapping work and coordinate), and
# its title says so ("lab R1 preset#2 cfg=real repo=own"). The daemon runs under env -i (nothing of the calling guild session leaks in) with
# GUILD_NO_WIRE=1, and it is built with a cloud address nobody listens on, so it never reaches the
# Guild cloud. It ships no rubrics (GUILD_NO_DEFAULT_RUBRICS=1) but the lab's routing script,
# so every builder and reviewer is Haiku at low effort. Claude runs on its own config in
# $LAB/claude when that is signed in, else on the real one. Every commission gets a $1 cap. A lab
# holds at most 12 work items (smoke and every run count), no launch starts once the lab has spent
# $15 (over every run in it), and after 90 minutes the open commissions are cancelled. When the
# run ends (or is interrupted), the daemon is stopped, every process whose environment names the lab's guild home is killed, and the
# database is copied to $LAB/lab-snap.db for:
#
#   go run ./cmd/commission-study -db $LAB/lab-snap.db -study sandbox -out docs/commission-study
#
# run and down touch only a folder smoke or run made (it holds .commission-lab). For tests,
# COMMISSION_LAB_GUILD names a guild binary to use instead of building one, and
# COMMISSION_LAB_POLL the seconds between polls and COMMISSION_LAB_DEADLINE_SEC the hard stop. scripts/commission-lab/test-commission-lab.sh
# checks the guards and the budget stop.
set -euo pipefail
cd "$(dirname "$0")/.."
here=scripts/commission-lab

replicates=3
max_open=4
max_commissions=12
budget_micros=15000000
deadline_sec=${COMMISSION_LAB_DEADLINE_SEC:-$((90 * 60))}
poll=${COMMISSION_LAB_POLL:-15}
marker=.commission-lab

die() { echo "commission-lab: $*" >&2; exit 2; }

# lab_pids DIR: every process of this user whose environment names DIR's guild home.
lab_pids() {
  ps -axE -o pid=,command= | awk -v want="GUILD_HOME=$1/h" '
    { for (i = 2; i <= NF; i++) if ($i == want) { print $1; next } }'
}

# kill_lab DIR: TERM, then KILL, every process lab_pids finds.
kill_lab() {
  local pids
  pids=$(lab_pids "$1")
  [ -n "$pids" ] || return 0
  # shellcheck disable=SC2086 # one word per pid
  kill $pids 2>/dev/null || true
  sleep 2
  pids=$(lab_pids "$1")
  # shellcheck disable=SC2086 # one word per pid
  [ -z "$pids" ] || kill -9 $pids 2>/dev/null || true
}

# lab_dir LAB prints LAB without trailing slashes; it must be absolute and not /.
lab_dir() {
  local dir=$1
  while [ "${dir%/}" != "$dir" ]; do dir=${dir%/}; done
  case $dir in /?*) echo "$dir";; *) die "LAB must be an absolute path other than /, not '$1'";; esac
}

# require_lab DIR: DIR is a folder smoke or run made.
require_lab() {
  [ -f "$1/$marker" ] || die "$1 is not a lab folder (no $marker in it); nothing stopped, started or deleted"
}

down() {
  local dir
  dir=$(lab_dir "$1")
  [ -e "$dir" ] || exit 0
  require_lab "$dir"
  kill_lab "$dir"
  rm -rf "$dir"
}

# g runs the lab's guild with the lab's environment only.
g() { env -i "${labenv[@]}" "$LAB/bin/guild" "$@"; }

# claude_mode picks the claude config: "lab" when $LAB/claude is signed in, else "real".
claude_mode() {
  local claude=$1 status
  status=$(env -i "${baseenv[@]}" CLAUDE_CONFIG_DIR="$LAB/claude" "$claude" auth status 2>/dev/null || true)
  if grep -q '"loggedIn": *true' <<<"$status"; then echo lab; return; fi
  status=$(env -i "${baseenv[@]}" "$claude" auth status 2>/dev/null || true)
  if grep -q '"loggedIn": *true' <<<"$status"; then echo real; return; fi
  die "claude is not signed in (claude auth status)"
}

stop_daemon() {
  [ -n "${daemon_pid:-}" ] || return 0
  g quit >/dev/null 2>&1 || true
  for _ in $(seq 1 60); do kill -0 "$daemon_pid" 2>/dev/null || break; sleep 0.5; done
  kill_lab "$LAB"
  if [ -f "$LAB/h/guild.db" ] && command -v sqlite3 >/dev/null; then
    sqlite3 "$LAB/h/guild.db" ".backup '$LAB/lab-snap.db'"
  fi
  echo "processes left under $LAB:"
  ps -axE -o pid=,command= | grep -F "$LAB" | grep -v grep || echo "  none"
  echo "LAB=$LAB"
  daemon_pid=
}

start_daemon() {
  (cd "$LAB" && exec env -i "${labenv[@]}" "$LAB/bin/guild" daemon >>"$LAB/daemon.out" 2>&1) &
  daemon_pid=$!
  trap stop_daemon EXIT
  trap 'exit 130' INT TERM
  for _ in $(seq 1 150); do
    g work ls --json >/dev/null 2>&1 && return
    sleep 0.2
  done
  die "the lab daemon did not start; see $LAB/daemon.out"
}

configure() {
  for key in model work_planner_model work_manager_model work_worker_model; do
    g config set "$key" haiku >/dev/null
  done
  g config set work_cost_cap_usd 1 >/dev/null
}

# add_repo NAME: a fresh git copy of the fixture at $LAB/code/NAME (NAME-2, NAME-3 and so on when
# an earlier run took NAME), added to the lab's guild; prints the name it got.
add_repo() {
  local name=$1 n=1
  while [ -e "$LAB/code/$name" ]; do n=$((n + 1)); name="$1-$n"; done
  local repo="$LAB/code/$name"
  mkdir -p "$LAB/code"
  cp -R "$here/fixture" "$repo"
  git -C "$repo" init -q -b main
  git -C "$repo" add .
  git -C "$repo" -c user.name=lab -c user.email=lab@example.invalid commit -qm "Initial commit"
  g repo add "$repo" "$name" >/dev/null
  echo "$name"
}

# launches prints one line per commission to start: "REQUEST ARM REPLICATE FLAGS...".
launches() {
  local copies=$1 req arm flags i
  while read -r req arm flags; do
    case $req in ''|'#'*) continue;; esac
    for i in $(seq 1 "$copies"); do echo "$req $arm $i $flags"; done
  done < "$here/arms.txt"
}

# open_filter keeps the unfinished work items: a finished one is done, merged, not merged or
# cancelled.
open_filter='select(.phase as $p | ["done","merged","not_merged","cancelled"] | index($p) | not)'

# tend answers what waits on the owner: every question with --you-decide, every approval with
# approve. A commission paused at its cap is cancelled (raising the cap would break the budget).
tend() {
  local id paused needs entry kind
  while read -r id paused needs; do
    if [ "$paused" = true ]; then
      echo "cancelling $id: paused (cost cap)"; g work cancel "$id" >/dev/null || true; continue
    fi
    [ "$needs" -gt 0 ] || continue
    while read -r entry kind; do
      case $kind in
      owner_question)
        g work answer "$id" "$entry" --you-decide >/dev/null ||
          echo "commission-lab: warning: answering question $entry of $id failed" >&2;;
      approval_request)
        g work approve "$id" >/dev/null || echo "commission-lab: warning: approving $id failed" >&2;;
      esac
    done < <(g work show "$id" --json | jq -r '.open_items[]? | "\(.id) \(.kind)"')
  done < <(jq -r ".work[] | $open_filter | \"\(.id) \(.paused // false) \(.needs_you)\"" "$LAB/list.json")
}

drive() {
  local plan=("$@") next=0 started=$SECONDS spent open title repo req arm rep flags
  while :; do
    g work ls --all --json > "$LAB/list.json"
    spent=$(jq '[.work[].cost_micros] | add // 0' "$LAB/list.json")
    open=$(jq "[.work[] | $open_filter] | length" "$LAB/list.json")
    if [ $((SECONDS - started)) -ge "$deadline_sec" ]; then
      echo "hard stop: ${deadline_sec}s; cancelling the open commissions"
      jq -r ".work[] | $open_filter | .id" "$LAB/list.json" | while read -r id; do g work cancel "$id" >/dev/null || true; done
      break
    fi
    tend
    if [ "$spent" -ge "$budget_micros" ] && [ "$next" -lt "${#plan[@]}" ]; then
      echo "budget stop: \$$((spent / 1000000)) spent; launching no more ($next of ${#plan[@]} launched)"
      plan=("${plan[@]:0:$next}")
    fi
    while [ "$open" -lt "$max_open" ] && [ "$next" -lt "${#plan[@]}" ]; do
      read -r req arm rep flags <<<"${plan[$next]}"
      title="lab $req $arm#$rep cfg=$mode repo=own"
      repo=$(add_repo "$(printf '%s-%s-%s' "$req" "$arm" "$rep" | tr '[:upper:]' '[:lower:]')")
      # shellcheck disable=SC2086 # flags are words from arms.txt
      g work new "$(cat "$here/requests/$req.txt")" -r "$repo" --title "$title" --autonomy 1 -m haiku --cap 1 $flags >/dev/null
      echo "launched: $title"
      next=$((next + 1)); open=$((open + 1))
    done
    if [ "$next" -ge "${#plan[@]}" ] && [ "$open" -eq 0 ]; then break; fi
    sleep "$poll"
  done
  echo "spent: $spent micros over $next commissions"
}

# new_lab makes LAB and puts the guild binary in it.
new_lab() {
  LAB=$(mktemp -d "${COMMISSION_LAB_PARENT:-/tmp}/cl.XXXXXX")
  : > "$LAB/$marker"
  trap 'rm -rf "$LAB"' EXIT
  mkdir -p "$LAB/bin" "$LAB/h"
  if [ -n "${COMMISSION_LAB_GUILD:-}" ]; then
    cp "$COMMISSION_LAB_GUILD" "$LAB/bin/guild"
  else
    go build -ldflags "-X github.com/nickreck/guild/internal/config.cloudURL=http://127.0.0.1:9" -o "$LAB/bin/guild" ./cmd/guild
  fi
}

# lab COPIES [LAB] runs every arm COPIES times, in a new lab or again in LAB.
lab() {
  local copies=$1
  command -v jq >/dev/null || die "jq is needed"
  if [ -n "${2:-}" ]; then
    LAB=$(lab_dir "$2")
    require_lab "$LAB"
  else
    new_lab
  fi
  local claude
  claude=$(command -v claude) || die "claude is not installed"
  # USER and LOGNAME are how claude finds its login in the Keychain.
  baseenv=(HOME="$HOME" USER="${USER:-}" LOGNAME="${LOGNAME:-}" SHELL="${SHELL:-/bin/sh}" PATH="$PATH"
    TMPDIR="${TMPDIR:-/tmp}" LANG="${LANG:-en_US.UTF-8}")
  mode=$(claude_mode "$claude")
  echo "LAB=$LAB claude config: $mode"
  labenv=("${baseenv[@]}" GUILD_HOME="$LAB/h" GUILD_NO_WIRE=1 GUILD_EMBEDDER=hash GUILD_CLAUDE_BIN="$claude"
    GUILD_NO_DEFAULT_RUBRICS=1)
  [ "$mode" = real ] || labenv+=(CLAUDE_CONFIG_DIR="$LAB/claude")
  mkdir -p "$LAB/h/rubrics/routing"
  cp "$here/haiku routing.py" "$LAB/h/rubrics/routing/"
  start_daemon
  configure
  local plan=() existing room
  while read -r line; do plan+=("$line"); done < <(launches "$copies")
  [ "$copies" -gt 1 ] || plan=("${plan[0]}")
  existing=$(g work ls --all --json | jq '.work | length')
  room=$((max_commissions - existing))
  if [ "$room" -le 0 ]; then
    echo "limit: the lab already holds $existing work items of $max_commissions; launching none"
    return
  fi
  if [ "$room" -lt "${#plan[@]}" ]; then
    echo "limit: the lab already holds $existing work items of $max_commissions; launching at most $room"
    plan=("${plan[@]:0:$room}")
  fi
  drive "${plan[@]}"
}

case ${1:-} in
smoke) lab 1 "${2:-}";;
run) lab "$replicates" "${2:-}";;
down) down "${2:-}";;
*) echo "usage: scripts/commission-lab.sh smoke|run [LAB] | down LAB" >&2; exit 2;;
esac
