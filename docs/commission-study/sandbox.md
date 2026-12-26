# Sandbox: run-to-run noise

11 finished lab commissions: 0 on a repo of their own and 11 sharing one repo. 1 work item was left out of the lab snapshot (not finished, cancelled or without cost). Claude config: real.

Each total equals planning + master + builders + reviewers of the merged pieces for 11 of 11 commissions.

## Per group

**Confounded.** These commissions ran 4 at a time on one shared repo, so Guild flagged them to each other as overlapping work and their masters coordinated: they are not independent replicates, and their spread is not clean run-to-run noise (scripts/commission-lab/runs.md has the overlap notices and the runs that needed a nudge). Overlap and coordination add spread of their own, so read σ and the floor below as a rough upper bound. Median (range) of each measure; σ is the standard deviation of the log across replicates (≈ the coefficient of variation).

| group | n | total cost ($) | planning cost ($) | wall time (min) | merged pieces | σ log total cost ($) | σ log wall time (min) |
| --- | --- | --- | --- | --- | --- | --- | --- |
| R1 discovery5 | 3 | 0.0689 (0.0585 to 0.201) | 0.0201 (0.0158 to 0.0214) | 1.25 (1.00 to 1.50) | 1.00 (1.00 to 1.00) | 0.670 | 0.203 |
| R1 preset | 3 | 0.0646 (0.0489 to 0.0673) | 0.0160 (0.0135 to 0.0167) | 1.37 (1.05 to 1.50) | 1.00 (1.00 to 1.00) | 0.173 | 0.185 |
| R2 preset | 2 | 0.0594 (0.0486 to 0.0703) | 0.0164 (0.0149 to 0.0179) | 1.58 (1.13 to 2.02) | 1.00 (1.00 to 1.00) | 0.260 | 0.407 |
| R3 preset | 3 | 0.0581 (0.0538 to 0.280) | 0.0145 (0.0136 to 0.0146) | 1.20 (1.17 to 29.0) | 1.00 (1.00 to 1.00) | 0.932 | 1.85 |

## Noise floor

| measure | pooled σ of log | degrees of freedom | best possible median miss |
| --- | --- | --- | --- |
| total cost ($) | 0.628 | 7 | ×1.53 |
| wall time (min) | 1.01 | 7 | ×1.98 |

σ is pooled within groups: √(Σ (log x − group mean)² ÷ Σ (n − 1)) over groups with 2 or more runs. Even a predictor that knew each group's true median would miss a run by exp(0.674·σ) at the median (the median of |Z| for a normal Z is 0.674).

## Pilot: R1 discovery5 against R1 preset (n=3 against n=3)

A pilot: too few runs for a verdict.

| measure | R1 discovery5 | R1 preset | ratio of medians |
| --- | --- | --- | --- |
| total cost ($) | 0.0585, 0.0689, 0.201 | 0.0489, 0.0646, 0.0673 | ×1.07 |
| wall time (min) | 1.00, 1.25, 1.50 | 1.05, 1.37, 1.50 | ×0.915 |

## Clean rerun

No commission ran on a repo of its own yet. Its result replaces the upper bound above:

    scripts/commission-lab.sh run            # prints LAB=...; or run again in a lab: run LAB
    go run ./cmd/commission-study -db LAB/lab-snap.db -study sandbox -out docs/commission-study
    scripts/commission-lab.sh down LAB
