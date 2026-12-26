# Commission lab runs

What happened in each run of `scripts/commission-lab.sh`, beyond what the lab snapshot holds.
The study page made from the snapshot is `docs/commission-study/sandbox.md`.

## Smoke, 2026-12-26

One commission (R1, preset). Plan, one piece built and reviewed by Haiku, merged, phase `done` in
67 s for $0.051 list price. Its total was exactly the sum of its three sessions (manager,
builder, reviewer). The usage the daemon backfilled from other Claude sessions on the machine was
not counted in it. Not in the study.

## Run 1, 2026-12-26 14:02 to 14:46: shared repo (confounded)

- 12 commissions: R1, R2 and R3 at the preset, and R1 at Discovery 5, 3 times each, at most 4 at
  once, all on **one shared repo**. Haiku at low effort for every role, a $1 cap each, autonomy 1.
- Claude config: real. A separate `CLAUDE_CONFIG_DIR` was not signed in.
- $1.11 list price in total. No budget or time stop fired.
- Guild flagged the commissions to each other as overlapping work: 78 `overlap` entries, on every
  one of the 12 (2 to 11 each). The masters coordinated across commissions.
- Two commissions were nudged by hand with `guild work message` ("independent lab replicates ...
  don't wait for them") after their masters held their pieces until the others merged, which
  never happens in a lab without a remote:
  - R3 preset#2 then finished. Its wall time (29 min) is the outlier of its group.
  - R2 preset#3's piece then failed after 3 review rounds. The master's decision started nothing
    for 12 minutes, so it was cancelled by hand. It is the one work item the study leaves out.
- After the run, the daemon was stopped and no process was left under the lab's folder.

## Clean rerun: not run

The fix (a repo of its own per commission, titles ending `repo=own`) is in the script. Running it
was refused twice by Claude Code's auto mode, so the floor in `sandbox.md` is the confounded
upper bound from run 1. The owner can run it from their own terminal (the commands are at the end
of `sandbox.md`). Its result replaces the upper bound.
