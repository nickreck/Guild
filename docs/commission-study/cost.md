# Commission cost

Every score leaves one commission out: a predictor is fitted on the others and predicts it. Any choice (feature set, ridge λ, shrinkage κ) is made inside that fold by an inner leave-one-out, so it is out of sample too. Median miss is exp(median |log(actual/predicted)|), bias the geometric mean of actual/predicted, and in P15–P85 the share of actuals inside the predicted range (meant to be 70%).

Each comparison is the candidate's median miss over the baseline's on the commissions both scored, with a 95% interval from 2000 paired bootstrap resamples. The interval counts only resamples with a finite ratio: a resample in which the baseline is exact is dropped. A candidate beats the baseline only when the whole interval is below 1.

Data: 54 commissions, 191 merged pieces. 25 carry a planning estimate, 3 a recorded approval forecast. 3 pieces were regraded after the first plan. 0 commissions have more planned pieces than merged ones. 0 lack a merged piece, a planning time or a planner price ratio and are skipped by the commission models.

## At kickoff

Known: the sizing model's piece guess (2 when it made none), the planner's price ratio, the Discovery and Plan detail dials and the number of repos. The log-linear model is a ridge on those, λ chosen among 0.3, 1, 3 and 10.

### Planning cost

| predictor | n | median miss | bias | in P15–P85 |
| --- | --- | --- | --- | --- |
| recorded planning estimate (today) | 25 | ×1.51 | 1.30 | 68.0% |
| median | 54 | ×1.58 | 1.05 | 66.7% |
| served planning refit | 54 | ×1.73 | 0.848 | 74.1% |
| kickoff log-linear | 54 | ×1.53 | 0.923 | 64.8% |

- median ÷ recorded planning estimate (today) median miss: 1.00 (95% interval 0.714 to 1.22): no better than noise. Shared commissions: 25.
- served planning refit ÷ recorded planning estimate (today) median miss: 1.14 (95% interval 0.798 to 1.36): no better than noise. Shared commissions: 25.
- kickoff log-linear ÷ recorded planning estimate (today) median miss: 1.03 (95% interval 0.671 to 1.35): no better than noise. Shared commissions: 25.

Choices across the outer folds (kickoff log-linear): λ=0.300 0, λ=1.00 0, λ=3.00 5, λ=10.0 49.

### Total cost

Today's forecast at kickoff covers planning only, so the baseline is the median total.

| predictor | n | median miss | bias | in P15–P85 |
| --- | --- | --- | --- | --- |
| median | 54 | ×2.58 | 1.20 | 68.5% |
| kickoff log-linear | 54 | ×2.04 | 0.986 | 57.4% |

- kickoff log-linear ÷ median median miss: 0.790 (95% interval 0.600 to 1.04): no better than noise. Shared commissions: 54.

Choices across the outer folds (kickoff log-linear): λ=0.300 7, λ=1.00 3, λ=3.00 8, λ=10.0 36.

**Verdict (kickoff, total cost):** kickoff log-linear, chosen inside each fold, misses by ×2.04 against ×2.58 for median: no better than noise.

## At plan approval

Today's forecast is stood in for by the served forecast refitted on the other commissions (served refit): what planning actually cost plus the forecast of builders, reviewers and the master. Only a few commissions recorded the forecast they were approved with, so that row is shown without a verdict. The served refit is scored with the actual planning cost and the actual merged pieces, not the plan as approved, so it is somewhat optimistic about what was known at approval. The newest plan graph is the only one the dataset keeps, so the variant on first grades stands in for the plan as approved: it forecasts each piece with the grade the first plan gave it. The verdicts use the nested served refit on final grades.

### Total cost

| predictor | n | median miss | bias | in P15–P85 |
| --- | --- | --- | --- | --- |
| served refit (base) | 54 | ×1.24 | 0.993 | 75.9% |
| served refit (kind_effort) | 54 | ×1.18 | 0.995 | 68.5% |
| served refit (categories) | 54 | ×1.20 | 0.978 | 70.4% |
| served refit (nested set) | 54 | ×1.20 | 0.986 | 64.8% |
| served refit (nested set), first grades | 54 | ×1.22 | 0.982 | 64.8% |
| commission log-linear + plan cost | 54 | ×1.24 | 0.971 | 64.8% |
| nested: served set or commission log-linear | 54 | ×1.20 | 0.986 | 64.8% |
| median | 54 | ×2.58 | 1.20 | 68.5% |
| recorded approval forecast + plan cost (too few for a verdict) | 3 | ×1.28 | 1.08 | 100% |

The commission log-linear model predicts the cost after planning from the log of the summed routing estimates of the pieces, the log of the planning time, the summed dependencies and the share of pieces an opus model reviews, and adds what planning cost. The nested choice picks, inside each fold, among the three served sets and the commission log-linear model.

- served refit (base) ÷ served refit (nested set) median miss: 1.03 (95% interval 0.938 to 1.07): no better than noise. Shared commissions: 54.
- served refit (kind_effort) ÷ served refit (nested set) median miss: 0.983 (95% interval 0.947 to 1.00): no better than noise. Shared commissions: 54.
- served refit (categories) ÷ served refit (nested set) median miss: 0.999 (95% interval 0.920 to 1.03): no better than noise. Shared commissions: 54.
- served refit (nested set), first grades ÷ served refit (nested set) median miss: 1.02 (95% interval 1.00 to 1.06): no better than noise. Shared commissions: 54.
- commission log-linear + plan cost ÷ served refit (nested set) median miss: 1.04 (95% interval 0.923 to 1.19): no better than noise. Shared commissions: 54.
- nested: served set or commission log-linear ÷ served refit (nested set) median miss: 1.00 (95% interval 1.00 to 1.00): no better than noise. Shared commissions: 54.
- median ÷ served refit (nested set) median miss: 2.15 (95% interval 1.52 to 2.70): worse than the baseline. Shared commissions: 54.

Choices across the outer folds (served refit (nested set)): served refit (base) 0, served refit (kind_effort) 47, served refit (categories) 7.

Choices across the outer folds (nested: served set or commission log-linear): served refit (base) 0, served refit (kind_effort) 47, served refit (categories) 7, commission log-linear + plan cost 0.

**Verdict (approval, total cost):** nested: served set or commission log-linear, chosen inside each fold, misses by ×1.20 against ×1.20 for served refit (nested set): no better than noise.

### Master after planning

Each variant is a ridge on the log of the planner's price ratio and the features named, λ nested.

| predictor | n | median miss | bias | in P15–P85 |
| --- | --- | --- | --- | --- |
| served master refit | 54 | ×1.63 | 1.00 | 81.5% |
| median | 54 | ×1.94 | 1.41 | 66.7% |
| log pieces | 54 | ×1.51 | 0.935 | 57.4% |
| + log plan time | 54 | ×1.55 | 0.951 | 66.7% |
| + Σ depends_on | 54 | ×1.42 | 0.921 | 63.0% |

- log pieces ÷ served master refit median miss: 0.927 (95% interval 0.848 to 1.07): no better than noise. Shared commissions: 54.
- + log plan time ÷ served master refit median miss: 0.953 (95% interval 0.813 to 1.05): no better than noise. Shared commissions: 54.
- + Σ depends_on ÷ served master refit median miss: 0.872 (95% interval 0.791 to 0.983): beats the baseline. Shared commissions: 54.

### Builders and reviewers

| predictor | n | median miss | bias | in P15–P85 |
| --- | --- | --- | --- | --- |
| served pieces refit (no correction) | 54 | ×1.39 | 0.907 | 79.6% |
| median | 54 | ×4.06 | 1.02 | 68.5% |

- median ÷ served pieces refit (no correction) median miss: 2.92 (95% interval 1.80 to 4.06): worse than the baseline. Shared commissions: 54.

## Mid-flight, after 1 merged piece

Scored on commissions with more pieces than 1, on what the remaining pieces' builders and reviewers cost. The baseline forecasts them with the served piece models (base set) refitted on the other commissions. The correction scales that by exp(mean log miss of the first 1 merged piece · 1/(1+κ)). The nested choice picks, inside each fold, no correction or κ among 0.5, 1, 2, 4, 8 and 16 (a tie goes to no correction).

| predictor | n | median miss | bias | in P15–P85 |
| --- | --- | --- | --- | --- |
| served pieces refit (no correction) | 37 | ×1.37 | 0.981 | 73.0% |
| nested correction | 37 | ×1.41 | 0.992 | 73.0% |
| median | 37 | ×3.68 | 0.964 | 67.6% |

- nested correction ÷ served pieces refit (no correction) median miss: 1.03 (95% interval 1.00 to 1.07): no better than noise. Shared commissions: 37.

Choices across the outer folds (nested correction): served pieces refit (no correction) 21, κ=0.500 0, κ=1.00 0, κ=2.00 0, κ=4.00 1, κ=8.00 14, κ=16.0 1.

**Verdict (mid-flight k=1):** nested correction, chosen inside each fold, misses by ×1.41 against ×1.37 for served pieces refit (no correction): no better than noise.

## Mid-flight, after 2 merged pieces

Scored on commissions with more pieces than 2, on what the remaining pieces' builders and reviewers cost. The baseline forecasts them with the served piece models (base set) refitted on the other commissions. The correction scales that by exp(mean log miss of the first 2 merged pieces · 2/(2+κ)). The nested choice picks, inside each fold, no correction or κ among 0.5, 1, 2, 4, 8 and 16 (a tie goes to no correction).

| predictor | n | median miss | bias | in P15–P85 |
| --- | --- | --- | --- | --- |
| served pieces refit (no correction) | 25 | ×1.40 | 1.12 | 60.0% |
| nested correction | 25 | ×1.40 | 1.12 | 60.0% |
| median | 25 | ×2.58 | 0.633 | 64.0% |

- nested correction ÷ served pieces refit (no correction) median miss: 1.00 (95% interval 1.00 to 1.04): no better than noise. Shared commissions: 25.

Choices across the outer folds (nested correction): served pieces refit (no correction) 24, κ=0.500 0, κ=1.00 0, κ=2.00 0, κ=4.00 0, κ=8.00 0, κ=16.0 1.

**Verdict (mid-flight k=2):** nested correction, chosen inside each fold, misses by ×1.40 against ×1.40 for served pieces refit (no correction): no better than noise.

## Mid-flight, after 3 merged pieces

Scored on commissions with more pieces than 3, on what the remaining pieces' builders and reviewers cost. The baseline forecasts them with the served piece models (base set) refitted on the other commissions. The correction scales that by exp(mean log miss of the first 3 merged pieces · 3/(3+κ)). The nested choice picks, inside each fold, no correction or κ among 0.5, 1, 2, 4, 8 and 16 (a tie goes to no correction).

| predictor | n | median miss | bias | in P15–P85 |
| --- | --- | --- | --- | --- |
| served pieces refit (no correction) | 18 | ×1.56 | 1.52 | 44.4% |
| nested correction | 18 | ×1.60 | 1.54 | 38.9% |
| median | 18 | ×2.47 | 1.07 | 61.1% |

- nested correction ÷ served pieces refit (no correction) median miss: 1.03 (95% interval 0.999 to 1.08): no better than noise. Shared commissions: 18.

Choices across the outer folds (nested correction): served pieces refit (no correction) 13, κ=0.500 0, κ=1.00 0, κ=2.00 0, κ=4.00 0, κ=8.00 0, κ=16.0 5.

**Verdict (mid-flight k=3):** nested correction, chosen inside each fold, misses by ×1.60 against ×1.56 for served pieces refit (no correction): no better than noise.

## Calibration

For the nested choice of each moment: the share of actuals inside its P15–P85 range, and the factor its ranges would have to be widened by (in log terms, around the P50) to hold 70%.

| moment | predictor | n | in P15–P85 | width for 70% |
| --- | --- | --- | --- | --- |
| kickoff, total cost | kickoff log-linear | 54 | 57.4% | ×1.20 |
| approval, total cost | nested: served set or commission log-linear | 54 | 64.8% | ×1.11 |
| mid-flight k=1 | nested correction | 37 | 73.0% | ×0.962 |
| mid-flight k=2 | nested correction | 25 | 60.0% | ×1.23 |
| mid-flight k=3 | nested correction | 18 | 38.9% | ×1.30 |

A width under 1 means the ranges are wider than they need to be. n/a means fewer than 10 scored commissions or no range.
