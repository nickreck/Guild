# Commission wall time

54 commissions. Every score leaves one commission out; every lambda is chosen inside that fold. Times are in hours. Oracles use what is known only after the build and show a ceiling, not a forecast.

## Where the wall time goes

Wall time runs from the commission's creation to its last piece merged; its five parts add up to it exactly. 54 commissions with a wall time; median wall time 0.451 hours.

| part | median share | P85 share | median hours |
| --- | --- | --- | --- |
| planning (agent) | 13.7% | 31.9% | 0.0657 |
| owner wait while planning | 0.926% | 13.1% | 0.0153 |
| waiting for plan approval | 0% | 2.59% | 0 |
| building (agent) | 76.5% | 89.4% | 0.357 |
| owner wait while building | 0% | 0% | 0 |

After the wall time, the wait from the last piece merged to the pull request merged (merge wait) has median 0.166 and P85 0.651 hours, over 54 commissions; it is not part of any prediction below.

## Build time

Build time runs from the plan's approval to the last piece merged (building plus owner wait while building). Critical paths schedule the plan graph as Guild does, at most 3 pieces at once (the default; the snapshot's own setting is not read), with unmerged pieces counted as done. Forecast piece durations come from the served duration model on base features, refitted on the other commissions. The log-linear model is on [log pieces, log longest chain in pieces, mean grade, log planning time].

| predictor | n | median miss | bias | in P15–P85 |
| --- | --- | --- | --- | --- |
| median | 54 | ×2.59 | 1.18 | 66.7% |
| recorded approval forecast (n=4, no verdict) | 4 | ×1.59 | 1.54 | n/a |
| oracle: sum of actual piece durations | 54 | ×1.04 | 0.919 | n/a |
| oracle: critical path of actual piece durations | 54 | ×1.01 | 1.04 | n/a |
| sum of forecast piece durations | 54 | ×1.74 | 0.916 | n/a |
| critical path of forecast piece durations | 54 | ×1.67 | 1.08 | n/a |
| log-linear (nested λ) | 54 | ×1.49 | 1.00 | 61.1% |

The log-linear model skips 0 commissions with no plan graph, no piece or no planning time.

Against the median:

- oracle: sum of actual piece durations ÷ median median miss: 0.403 (95% interval 0.272 to 0.615): beats the baseline (on 54 shared commissions)
- oracle: critical path of actual piece durations ÷ median median miss: 0.390 (95% interval 0.263 to 0.580): beats the baseline (on 54 shared commissions)
- sum of forecast piece durations ÷ median median miss: 0.671 (95% interval 0.420 to 1.05): no better than noise (on 54 shared commissions)
- critical path of forecast piece durations ÷ median median miss: 0.645 (95% interval 0.420 to 0.978): beats the baseline (on 54 shared commissions)
- log-linear (nested λ) ÷ median median miss: 0.573 (95% interval 0.375 to 0.912): beats the baseline (on 54 shared commissions)

Critical path against the sum:

- oracle: critical path of actual piece durations ÷ oracle: sum of actual piece durations median miss: 0.967 (95% interval 0.898 to 0.994): beats the baseline (on 54 shared commissions)
- critical path of forecast piece durations ÷ sum of forecast piece durations median miss: 0.961 (95% interval 0.838 to 1.08): no better than noise (on 54 shared commissions)

## Owner wait

Owner wait is the time an approval request or owner question waited for its answer (overlaps counted once), including the wait for the plan approval. 20 of 54 commissions had none; a miss factor cannot score a wait of 0, so the table scores the 34 with some, and the prediction is trained on all. An ask is an owner question, or the plan approval when the owner approved it (the system approved most plans without asking).

| predictor | n | median miss | bias | in P15–P85 |
| --- | --- | --- | --- | --- |
| median | 34 | ×2.22 | 0.977 | 70.6% |
| per-ask wait × asks by Requirements | 34 | ×2.34 | 0.811 | n/a |

- per-ask wait × asks by Requirements ÷ median median miss: 1.05 (95% interval 0.785 to 1.26): no better than noise (on 34 shared commissions)

## Planning agent time

The planning estimate is recorded at kickoff from the sizing model's guess (it predicts planning until the plan is ready, owner waits included); the refit is the same kind of model, log-linear on log guessed pieces, fitted on the other commissions' planning agent time. It skips 29 commissions with no guess.

| predictor | n | median miss | bias | in P15–P85 |
| --- | --- | --- | --- | --- |
| median | 54 | ×1.71 | 1.08 | 68.5% |
| recorded planning estimate | 25 | ×1.44 | 0.942 | n/a |
| refit on log guessed pieces | 25 | ×1.52 | 1.00 | 60.0% |
| recorded planning estimate, else refit, else median | 54 | ×1.66 | 0.899 | 65.5% |

## Total wall time

The composed prediction adds the planning prediction above, the build agent time (the log-linear build model, nested λ, fitted on build agent time) and the owner-wait prediction. A recorded planning estimate includes owner waits while planning, which the owner-wait part also counts (the decomposition above shows how small that part is).

| predictor | n | median miss | bias | in P15–P85 |
| --- | --- | --- | --- | --- |
| median | 54 | ×2.12 | 1.26 | 68.5% |
| planning + build agent + owner wait | 54 | ×1.45 | 0.922 | n/a |
| oracle: the same with the actual owner wait | 54 | ×1.40 | 0.936 | n/a |
| oracle: the actual agent time with the predicted owner wait | 54 | ×1.10 | 0.991 | n/a |

- planning + build agent + owner wait ÷ median median miss: 0.682 (95% interval 0.472 to 0.942): beats the baseline (on 54 shared commissions)

### Owner wait against agent time

Over 54 commissions the composed prediction misses agent time by 56.7 hours in all and owner wait by 12.1 hours: owner wait is 17.6% of the summed absolute error, and 23.1% of a typical commission's (the median of each commission's own share). The two oracle rows show the same from the other side: the miss left when one part is known exactly.

## How many comparisons

This page makes 9 comparisons at 95% with no correction for multiplicity, so about 0.450 of them could look like a win by chance alone.
