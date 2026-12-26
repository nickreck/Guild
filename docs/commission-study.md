# Commission cost and time study

How well can the cost and the wall time of a whole commission be predicted, and which settings,
rubric weights, grade formulas and metrics help? This page gathers the answers. The generated
sections it draws on are in [`commission-study/`](commission-study/).

The study is offline. It changes nothing Guild serves: anything worth shipping is listed here as
a follow-up.

## Data

One owner's history, read from a snapshot of their Guild database on 2026-12-26.

| | count |
| --- | --- |
| commissions kept (finished, at least one merged piece, a recorded cost) | 54 |
| of them merged / done / not merged | 42 / 11 / 1 |
| work items left out: not finished | 2 |
| work items left out: no commission record (planning never ended) | 1 |
| work items left out: no merged piece | 1 |
| merged pieces of the kept commissions | 191 |
| kept commissions with a recorded approval forecast (cost) | 3 |
| kept commissions with a recorded approval forecast (time) | 4 |
| kept commissions with a recorded planning estimate | 25 |
| kept commissions where the owner was asked to approve the plan | 16 |
| distinct rubric versions | 3 |
| commissions created | 2026-12-19 to 2026-12-25 |

Median commission cost $9.58 (range $1.43 to $256); median wall time 27.0 minutes, from creation
to the last piece merged.

Few commissions carry the forecast the owner approved the plan with, so a comparison with it
rests on very few points; the refitted served forecast is the baseline where it is missing.

## How it is measured

Every score is out of sample: each commission is predicted by a model fitted on the others
(leave one commission out), and any choice (terms, weights, ridge strength) is made inside that
loop on the training commissions alone. A predictor is described by its median miss factor
(exp of the median |log(actual ÷ predicted)|), its bias (geometric mean of actual ÷ predicted),
the share of commissions inside its P15 to P85 range, and n. A candidate beats a baseline only
when the 95% interval of a paired bootstrap over commissions (2000 resamples, seed 1) of its
median miss ÷ the baseline's lies below 1.

Wall time is split exactly into planning agent time, owner waits while planning, the wait for
plan approval, build agent time and owner waits while building. Owner waits are the union of
every approval request and owner question until it was answered, so overlapping waits count
once. Planning ends at the approval request the owner approved; revisions before it count as
planning. The wait from the last piece merged to the pull request merged is reported apart.

## Rerun

```sh
sqlite3 -readonly ~/.guild/guild.db ".backup '$TMPDIR/guild-snap.db'"
go run ./cmd/commission-study -db "$TMPDIR/guild-snap.db" -study all -out docs/commission-study -seed 1
```

The tool refuses the live database (it would migrate it) and refuses to write a section that
holds a commission's objective or title.

## Findings

To come: commission cost, wall time, rubrics and grades, dials, mid-flight correction and
run-to-run noise.
