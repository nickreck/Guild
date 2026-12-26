# Dials and settings (observational)

**Observational.** The owner chose these settings per request, and the settings changed over time alongside the code, the rubrics and the models. A level's difference mixes its effect with the kind of request it was used for, so nothing here is causal. Coefficients control for log pieces and the mean final grade only.

54 commissions. Coefficient: the level's log difference from the reference level (the most common one) in a log-linear model on [log pieces, mean grade, level], with a 95% bootstrap interval over commissions (1000 resamples). A level with fewer than 3 commissions gets none.

## Discovery

| level | n | median total cost | median wall hours | cost coefficient | time coefficient |
| --- | --- | --- | --- | --- | --- |
| 1 | 2 | $2.23 | 0.100 | too few | too few |
| 2 | 6 | $6.23 | 0.350 | -0.230 (-0.557 to 0.0970) | -0.299 (-0.905 to 0.215) |
| 3 | 21 | $9.09 | 0.363 | reference | reference |
| 4 | 13 | $11.0 | 0.514 | 0.0730 (-0.258 to 0.398) | -0.0972 (-0.706 to 0.382) |
| 5 | 12 | $30.9 | 1.34 | 0.0859 (-0.268 to 0.453) | -0.0306 (-0.831 to 0.558) |

## Plan detail

| level | n | median total cost | median wall hours | cost coefficient | time coefficient |
| --- | --- | --- | --- | --- | --- |
| 1 | 1 | $3.04 | 0.163 | too few | too few |
| 3 | 12 | $3.05 | 0.140 | -0.176 (-0.533 to 0.120) | -0.376 (-0.986 to 0.150) |
| 4 | 20 | $10.3 | 0.474 | -0.196 (-0.482 to 0.0680) | -0.304 (-0.796 to 0.0899) |
| 5 | 21 | $11.2 | 0.631 | reference | reference |

## Requirements

| level | n | median total cost | median wall hours | cost coefficient | time coefficient |
| --- | --- | --- | --- | --- | --- |
| 1 | 4 | $2.80 | 0.117 | -0.658 (-1.06 to -0.179) | -0.797 (-1.23 to -0.394) |
| 2 | 23 | $7.55 | 0.363 | reference | reference |
| 3 | 21 | $18.5 | 0.587 | 0.0638 (-0.208 to 0.370) | 0.175 (-0.170 to 0.624) |
| 4 | 2 | $30.6 | 4.28 | too few | too few |
| 5 | 4 | $63.0 | 4.86 | 0.387 (-0.148 to 0.834) | 0.844 (0.323 to 1.48) |

## Supervision

| level | n | median total cost | median wall hours | cost coefficient | time coefficient |
| --- | --- | --- | --- | --- | --- |
| 1 | 3 | $3.04 | 0.163 | -0.270 (-1.06 to 0.901) | -0.688 (-1.05 to -0.146) |
| 2 | 8 | $6.14 | 0.242 | -0.145 (-0.538 to 0.171) | -0.533 (-0.992 to -0.0802) |
| 3 | 34 | $9.33 | 0.451 | reference | reference |
| 4 | 9 | $43.4 | 1.87 | -0.0344 (-0.467 to 0.342) | 0.0504 (-0.515 to 0.565) |

## Review rounds setting

| level | n | median total cost | median wall hours | cost coefficient | time coefficient |
| --- | --- | --- | --- | --- | --- |
| 2 | 1 | $34.0 | 0.868 | too few | too few |
| default | 53 | $9.54 | 0.439 | reference | reference |

## Consult limit

| level | n | median total cost | median wall hours | cost coefficient | time coefficient |
| --- | --- | --- | --- | --- | --- |
| default | 54 | $9.58 | 0.451 | reference | reference |

## Planner model

| level | n | median total cost | median wall hours | cost coefficient | time coefficient |
| --- | --- | --- | --- | --- | --- |
| opus | 4 | $19.5 | 0.565 | 0.138 (-0.440 to 0.804) | -0.274 (-0.852 to 0.294) |
| fable | 1 | $67.7 | 6.03 | too few | too few |
| claude-opus-5-5 | 49 | $9.54 | 0.439 | reference | reference |

## Rubrics

| level | n | median total cost | median wall hours | cost coefficient | time coefficient |
| --- | --- | --- | --- | --- | --- |
| 20d90491 | 29 | $8.69 | 0.439 | reference | reference |
| 4ff377ba | 10 | $9.11 | 0.405 | 0.214 (-0.0820 to 0.480) | -0.0501 (-0.539 to 0.381) |
| 97574b12 | 15 | $25.5 | 0.957 | 0.355 (0.0812 to 0.630) | 0.263 (-0.196 to 0.828) |

## Autonomy

| level | n | median total cost | median wall hours | cost coefficient | time coefficient |
| --- | --- | --- | --- | --- | --- |
| 1 | 45 | $10.0 | 0.486 | reference | reference |
| 3 | 3 | $9.12 | 0.353 | -0.337 (-1.20 to 0.202) | -0.415 (-1.64 to 0.270) |
| 4 | 6 | $6.23 | 0.350 | -0.249 (-0.510 to 0.0313) | -0.240 (-0.633 to 0.170) |

These tables give 32 coefficient intervals at 95% with no correction for multiplicity, so about 1.60 of them could exclude 0 by chance alone.

## Dial experiment arms

| arm | commissions |
| --- | --- |
| none | 54 |

The randomised dial experiment started on 2026-12-26, so almost no commission carries an arm yet.
