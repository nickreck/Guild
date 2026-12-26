# Commission cost and time study

How well can the cost and the wall time of a whole commission be predicted, and which settings,
rubric weights, grade formulas and metrics help? This page gathers the answers. The generated
sections it draws on are [cost](commission-study/cost.md),
[time](commission-study/time.md), [rubrics and grades](commission-study/rubric.md),
[dials](commission-study/dials.md) and [sandbox](commission-study/sandbox.md).

The study is offline. It changes nothing Guild serves: anything worth shipping is listed under
[What to ship](#what-to-ship) as a follow-up.

## Short answers

Each row is out of sample (leave one commission out), against the baseline named. The interval is
a 95% paired bootstrap over commissions of the ratio of median misses; a result "wins" only when
the whole interval is below 1. Nothing here is a verdict on a single piece.

| question | best honest predictor | median miss | against | ratio (95% interval) | verdict |
| --- | --- | --- | --- | --- | --- |
| 1. total cost at plan approval | served forecast refitted on history (nested choice of served sets) | ×1.20 | served refit, base set ×1.24 | 1.03 (0.938 to 1.07) for base | no better than noise: today's forecast is already the best of its family |
| 1. total cost at kickoff | kickoff log-linear, λ nested | ×2.04 | median total ×2.58 | 0.790 (0.600 to 1.04) | no better than noise; too wide to use as a number |
| 1. planning cost at kickoff | recorded planning estimate (today) | ×1.51 (n=25) | not beaten | the median, refit and log-linear all score 1.00 to 1.14 against it | no alternative beats it |
| 1. master cost after planning | master log-linear, + Σ depends_on | ×1.42 | served master refit ×1.63 | 0.872 (0.791 to 0.983) | beats the baseline; one of five variants tried, so a lead to confirm on new commissions |
| 2. build time (approval to last merge) | log-linear on pieces, longest chain, grade and planning time | ×1.49 | median ×2.59 | 0.573 (0.375 to 0.912) | beats the median; the critical path of forecast durations alone is ×1.67 |
| 2. total wall time | planning estimate + build log-linear + owner wait | ×1.45 | median ×2.12 | 0.682 (0.472 to 0.942) | beats the median |
| 2. owner wait | median wait × asks by Requirements | ×2.34 | median ×2.22 | 1.05 (0.785 to 1.26) | no better than noise |
| 3. commission cost, grade before floors | stored computed grade (no floors) | ×1.34 | stored final grade ×1.52 | 0.881 (0.792 to 0.965) | beats the baseline |
| 3. searched weights | weights searched inside each fold | ×1.37 | stored final grade ×1.52 | 0.901 (0.822 to 1.07) | no better than noise |
| 3. commission duration, grade | any grade formula | ×1.50 to ×1.71 | stored final grade ×1.64 | 0.884 to 1.05 | no formula beats noise on time |
| 4. dials | observational only | see [dials](commission-study/dials.md) | | | 6 intervals of 32 exclude zero; about 1.6 would by chance |
| 5. mid-flight, after 1 / 2 / 3 merged pieces | nested correction (usually no correction) | ×1.41 / ×1.40 / ×1.60 | served piece refit ×1.37 / ×1.40 / ×1.56 | 1.03 / 1.00 / 1.03 | no better than noise at any k |
| 6. run-to-run noise (sandbox) | pooled σ of log, 11 confounded runs | cost ×1.53, time ×1.98 | upper bounds | | not a clean floor: see [sandbox](commission-study/sandbox.md) |

The findings in one paragraph: a commission's **approval-time cost** is predictable to about ×1.2
from the history with today's served forecast, and nothing in this study beats it beyond noise
except a small master-model term. Its **kickoff cost** is not predictable beyond the recorded
planning estimate (×1.5) and the total is only ×2.0 at best. Its **wall time** is almost entirely
piece durations along the piece graph: the critical path over the *actual* durations is ×1.01, and
the error comes from forecasting the durations (×1.67 alone). The best honest commission time
forecast is about ×1.45. Among the rubric variants, the grade **before** the floors predicts cost
better than the final grade. Mid-flight correction does not help. The dials are observational and
mostly not significant.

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

Only 3 commissions carry the forecast the owner approved the plan with, so a comparison with it
rests on very few points. Today's approval forecast is therefore stood in for by the served
forecast refitted on the other commissions. The approval-time verdicts below use that refit.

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

## 1. Commission total cost

Full tables: [cost](commission-study/cost.md).

**At kickoff.** Planning cost: the recorded planning estimate (×1.51, n=25) is the best of the
four; no alternative beats it, and the ratios are 1.00 (median), 1.14 (served refit) and 1.03
(log-linear), all no better than noise. Total cost: the kickoff log-linear misses by ×2.04 (n=54)
against ×2.58 for the median, a ratio of 0.790 (0.600 to 1.04): no better than noise. Its P15 to P85
range holds 57% of actuals, and it would need widening by ×1.20 to hold 70%. A kickoff total is
known to about a factor of two.

**At plan approval.** The served forecast refitted on the other commissions misses total cost by
×1.20 (n=54, nested choice of its sets; 47 of 54 folds chose the kind-and-effort set, 7 the
categories). The base set is ×1.24, a ratio of 1.03 (0.938 to 1.07): no better than noise. A
commission log-linear on the summed piece forecasts, plan time, dependencies and opus reviewers
scores ×1.24 and does not beat it (1.04, 0.923 to 1.19). The median misses by ×2.58, so the median is
2.15 times worse than the served forecast (ratio 2.15, 1.52 to 2.70). Its P15 to P85 range holds 65% of
actuals; widening it by ×1.11 would hold 70%. The recorded approval forecast (n=3) misses by ×1.28;
too few for a verdict.

**Master after planning.** The master's own cost is best predicted by the served master refit
(×1.63) or by the same model with Σ depends_on added (×1.42, n=54). That ratio is 0.872 (0.791 to
0.983), so it beats the baseline. It is one of five variants tried, so treat it as a lead to confirm
on new commissions, not a settled result. Log pieces (0.927) and log planning time (0.953) do not
beat the baseline.

**Builders and reviewers.** The served piece refit misses by ×1.39 summed over pieces (n=54), against
×4.06 for the median.

**Mid-flight (question 5).** Scored on the remaining pieces' builder and reviewer cost, forecast by
the served piece models. After the first merged piece, the nested correction misses by ×1.41 against
×1.37 for no correction (ratio 1.03, 1.00 to 1.07, n=37). After two, ×1.40 against ×1.40 (1.00, 1.00 to
1.04, n=25). After three, ×1.60 against ×1.56 (1.03, 0.999 to 1.08, n=18). The nested choice picks
no correction in 21 of 37, 24 of 25 and 13 of 18 folds. Correction from a commission's earlier pieces
does not help at any k. The served piece models already beat the median (×3.68, ×2.58 and ×2.47
against ×1.37, ×1.40 and ×1.56), but their P15 to P85 ranges are not calibrated at k=3 (39 to 44%
hold, n=18: too few to say more).

## 2. Commission wall time

Full tables: [time](commission-study/time.md).

**Where the time goes.** Median shares of wall time: planning agent 13.7%, owner wait while
planning 0.9%, waiting for plan approval 0%, building agent 76.5%, owner wait while building 0%.
At the 85th percentile the planning agent share is 31.9%, the owner wait while planning 13.1% and
building 89.4%. The merge wait (last piece merged to pull request merged) is separate: median 0.17
hours, P85 0.65 hours. So a commission's time is mostly building, and building is mostly piece
durations.

**Build time (approval to last merge).** Against the median (×2.59):

- The log-linear model on pieces, longest chain, mean grade and planning time: ×1.49, ratio 0.573
  (0.375 to 0.912). It beats the median. Its P15 to P85 range holds 61%.
- Critical path of forecast piece durations: ×1.67, ratio 0.645 (0.420 to 0.978). It beats the
  median, but the log-linear is the better single build predictor. The study did not score a
  composition on the critical path.
- Sum of forecast piece durations: ×1.74, ratio 0.671 (0.420 to 1.05): no better than noise.
- Oracles, which use what is only known after the build and show a ceiling: the sum of actual
  durations ×1.04, the critical path of actual durations ×1.01. The critical path beats the sum
  even with actual durations (0.967, 0.898 to 0.994), but only just.
- Critical path against sum with forecast durations: 0.961 (0.838 to 1.08), no better than noise.

**Total wall time.** Planning (the recorded estimate where present) plus build (the log-linear)
plus owner wait misses by ×1.45 (n=54), against ×2.12 for the median. The ratio is 0.682 (0.472 to
0.942), which beats the baseline. Swapping in the actual owner wait gives ×1.40; swapping in the
actual agent time gives ×1.10. So the miss is mostly agent time.

**Owner wait (about a fifth of the error).** Owner wait is 17.6% of the summed absolute error on
total wall time and 23.1% of a typical commission's. The owner-wait model (median wait per ask ×
asks by the Requirements dial) misses by ×2.34 against ×2.22 for the median (ratio 1.05, 0.785 to
1.26, n=34). It is no better than noise, so owner wait should be a flat allowance, not a model.

**Planning agent time.** The recorded planning estimate misses by ×1.44 (n=25). A refit on log
guessed pieces misses by ×1.52. The median misses by ×1.71.

## 3. Rubrics, grades and weights

Full tables: [rubric](commission-study/rubric.md).

**Recomputing the shipped grade.** The shipped weights, rounded as Guild rounds, reproduce the stored
computed grade on all 85 pieces graded on the shipped categories. On the 106 pieces with another
rubric version the grade differs on 21, which is expected: those rubrics carry their own weights.

**Grade formulas, commission cost.** Builders plus reviewers, summed from piece models, leave one
commission out:

- Stored computed grade, before the floors: ×1.34, ratio 0.881 (0.792 to 0.965) against the stored
  final grade (×1.52). It beats the baseline. The floors lifted the grade of 53 of 191 pieces and are
  the only difference between the two. (Routing caveat below.)
- Weighted-mean formulas (shipped weights rounded, unrounded, stored mean, equal weights): 0.850
  (0.783 to 0.933), 0.891 (0.775 to 0.993), 0.876 (0.797 to 0.991), 0.863 (0.776 to 0.985). They
  all lean the same way and are one finding, not four.
- Max category, top-2 mean, tier, true facts, no grade and each single category: no better than the
  stored final grade. Category-level ratios range from 0.92 to 1.06.

**Grade formulas, commission duration.** No formula beats the stored final grade on sum of piece
durations: stored computed grade 0.996 (0.836 to 1.06), the best (top-2 mean) 0.884 (0.746 to 1.00),
the best weighted mean 0.916 (0.810 to 1.02). The grade does not predict duration better, so the
floors have no effect on time.

**Searched weights.** Coordinate descent over category weights (multiples 0, 0.5, 1, 2, 3 of the
shipped weights, at most three sweeps), searched inside each fold by 5-fold on the training
commissions. Commission cost: ×1.37, ratio 0.901 (0.822 to 1.07) against the stored final grade:
no better than noise. Duration: ×1.50, ratio 0.915 (0.782 to 1.01): no better than noise. The
picks are not stable enough to ship: the most-picked multiple for the security and verifiability
categories was 1.00, in 83% and 78% of folds, but ambiguity and cost moved a lot between folds (cost
was picked at 1.00 in only 30% of folds).

**How many comparisons.** The grade section makes 44 comparisons against the stored final grade at
95% with no correction, so about 2.2 could look like a win by chance. The weighted-mean family is one
finding.

## 4. Dials and settings (observational)

Full tables: [dials](commission-study/dials.md).

The owner chose each setting per request, and settings changed over time with the code, the
rubrics and the models. Nothing here is causal. Each coefficient controls only for log pieces and
mean grade. The study gives 32 coefficient intervals at 95% with no correction for multiplicity, so
about 1.6 of them could exclude zero by chance alone.

Six intervals exclude zero:

- Requirements level 1 (cost −0.658, −1.06 to −0.179; time −0.797, −1.23 to −0.394; n=4). This is
  the one the study checked first, and it rests on four commissions.
- Requirements level 5 (time +0.844, 0.323 to 1.48; n=4).
- Supervision levels 1 and 2 (time −0.688 and −0.533; n=3 and n=8).
- Rubric `97574b12` (cost +0.355, 0.081 to 0.630; n=15 against 29 for the reference rubric). Rubric
  versions are confounded with the time they were used, so this is not a rubric effect on its own.

Discovery, Plan detail, review rounds, consult limit, planner model and autonomy show no interval
that excludes zero. The randomised dial experiment (#253) started on 2026-12-26, so no commission
carries an arm yet.

## 5. Mid-flight (see section 1)

Mid-flight correction is covered with the cost figures above. It does not help at k=1, 2 or 3.

## 6. Run-to-run noise (sandbox)

Full tables: [sandbox](commission-study/sandbox.md).

The sandbox ran 11 finished lab commissions on the Haiku-only configuration. They shared one repo
and ran four at a time. Guild flagged them as overlapping and their masters coordinated, so they
are **not independent replicates**. Their spread is an upper bound on run-to-run noise, not a
measure of it.

| measure | pooled σ of log (df 7) | best possible median miss, exp(0.674σ) |
| --- | --- | --- |
| total cost | 0.628 | ×1.53 |
| wall time | 1.01 | ×1.98 |

The formula is the floor for a predictor that knows each request's true median. It is a floor only
for repeats of the same request, and the commissions here are repeats of three requests. So today's
approval forecast (×1.20) sits below these upper bounds, which says the bounds are loose, not that the
forecast beats noise. The study cannot say how far above a true floor the forecast sits; a clean rerun
(below) can.

The Discovery pilot (R1 at Discovery 5 against preset, 3 runs each) gives a cost ratio of medians of
×1.07 and a wall-time ratio of ×0.915. That is a pilot with too few runs for a verdict.

## What to ship

Each is a follow-up. None is made here. The gains are the ratios from the tables above.

1. **Grade input to the forecast: the stored computed grade (or the mean), not the floored final
   grade.** Gain: builders and reviewers cost, ratio 0.881 (0.792 to 0.965). Expected from
   the mean: 0.876 (0.797 to 0.991). Keep the floors for routing only. Files: `cloudapi/forecast`
   (Traits) and `internal/factory/forecast.go` (`TraitsOf`). Caveat: the grade also picks the
   model, so the offline gain can't see the change in what each piece costs.
2. **Add Σ depends_on to the master model.** Gain: master cost, from ×1.63 to ×1.42; ratio 0.872
   (0.791 to 0.983). Files: `cloudapi/forecast` (`fitCommissions`, `sizeFeatures`). Confirm on new
   commissions first: one of five variants, and the upper bound is 0.983.
3. **A commission time forecast: planning, plus build, plus a flat owner-wait allowance.** Gain
   with the study's composition: ×1.45 against ×2.12 for the median; ratio 0.682 (0.472 to 0.942). The
   build part is the log-linear model (×1.49; ratio 0.573, 0.375 to 0.912). The study does not score
   a build forecast from the critical path over duration forecasts, which alone is ×1.67 (0.645, 0.420
   to 0.978). The follow-up should score that composition with the scheduler in
   `internal/factory/duration.go` before it replaces the log-linear. Owner wait should be a flat
   allowance (the owner-wait model is no better than noise).
4. **Record an approval-time cost forecast on every commission.** Only 3 of 54 carry one (4 for
   time). With it, the next study can score today's forecast against the owner's approved figure
   instead of its refit. Gain: not measured. It is what makes the baseline checkable.

## What not to bother with

- **Kickoff total cost models.** Nothing beats the median or the recorded planning estimate beyond
  noise. The best total is ×2.0.
- **Mid-flight correction from earlier pieces.** No nested choice beats no correction at k=1, 2 or 3.
- **Searched rubric weights.** Nested searched weights are no better than the shipped formula
  (0.901 and 0.915, both intervals across 1).
- **Grade formulas other than the computed grade.** Max, top-2, tier, true facts and single categories
  are no better than the shipped weighted mean.
- **Owner-wait models.** They are no better than a median (1.05).
- **Dials as levers.** The dial effects are observational and mostly n≤8. Don't change a setting on
  these numbers without the randomised arm.
- **Refits of the planning estimate.** The recorded estimate is as good as any refit.

## Rerun

```sh
sqlite3 -readonly ~/.guild/guild.db ".backup '$TMPDIR/guild-snap.db'"
go run ./cmd/commission-study -db "$TMPDIR/guild-snap.db" -study all -out docs/commission-study -seed 1
```

The tool refuses the live database (it would migrate it) and refuses to write a section that
holds a commission's objective or title. `-study all` does not regenerate `sandbox.md`: on the
owner's data the sandbox study has nothing to say, so the committed sandbox section stays as it is.

To rerun the sandbox, from the repository root:

```sh
scripts/commission-lab.sh run            # prints LAB=...; or run again in a lab: run LAB
go run ./cmd/commission-study -db LAB/lab-snap.db -study sandbox -out docs/commission-study
scripts/commission-lab.sh down LAB
```

Keep the sandbox within its limits: 12 commissions, $15 of list price and 90 minutes. The script
owns its daemon and stops it on exit.

## What was not checked

- **Causal effects.** The grade's effect on the builder's model choice, and so on what each piece
  costs, is not visible offline. Neither are the dial effects.
- **Out-of-sample on new commissions.** Every number is leave-one-commission-out inside one
  owner's 54 commissions. Nothing was tested on another owner, another repo, or the commissions
  that will run after this snapshot.
- **Multiplicity.** Each section makes its own uncorrected comparisons (9 in the time study, 44 in
  the rubric study, 32 dial intervals). The Σ depends_on win is one of five master variants.
- **Clean sandbox noise.** The eleven runs shared one repo and were flagged as overlapping, so the
  σ values are upper bounds. No clean run exists yet.
- **Snapshot details.** The headline counts were checked: the run printed 54 kept commissions and 4
  left out, which is 58 work items; the snapshot's dates fall between 2026-12-19 and 2026-12-26. The
  other rows of the data table (the 16 approval requests, the 3 rubric versions, the 25 planning
  estimates) are the harness's own counts and were not re-derived here.
- **Go code.** This change edits no Go code. The study's Go tests were not rerun here; the docs-site
  test (`go test ./internal/docsite`) was.
- **Not in this change:** the Mac app, the API, GIFs and `api/openapi.json` are not affected.
