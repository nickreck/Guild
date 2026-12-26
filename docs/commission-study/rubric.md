# Rubrics, grade formulas and weights

54 commissions, 191 merged pieces. Every score leaves one commission out; the weight search is nested inside that fold.

## Recomputing the shipped grade

The shipped weights, rounded as Guild rounds, give a grade other than the stored computed grade on 0 of 85 pieces graded on the shipped categories, and on 21 of 106 pieces graded on a rubric with other categories (those rubrics carry their own weights, so a difference there is expected).

A category missing from a piece's rubric version is missing, not scored as 1: weighted means use the categories the piece has, and a single-category formula skips pieces without it.

The true-facts formula skips 0 of 191 pieces whose stored grade carries no fact record, and a commission with such a piece is not scored on it.

## Piece misses per grade formula

Log-linear per piece: builder cost on [grade, log builder price ratio], reviewer cost on [grade, log reviewer price ratio], duration on [grade]. Median miss factor, n pieces.

| formula | builder cost | reviewer cost | duration |
| --- | --- | --- | --- |
| stored final grade | ×1.86 (191) | ×1.35 (191) | ×1.80 (191) |
| stored computed grade (no floors) | ×1.77 (191) | ×1.33 (191) | ×1.70 (191) |
| no grade | ×2.01 (191) | ×1.37 (191) | ×2.06 (191) |
| shipped weights, rounded | ×1.77 (191) | ×1.33 (191) | ×1.63 (191) |
| shipped weights, unrounded | ×1.69 (191) | ×1.35 (191) | ×1.58 (191) |
| stored mean | ×1.72 (191) | ×1.35 (191) | ×1.67 (191) |
| equal weights | ×1.74 (191) | ×1.33 (191) | ×1.68 (191) |
| max category | ×1.79 (191) | ×1.35 (191) | ×1.77 (191) |
| top-2 mean | ×1.74 (191) | ×1.30 (191) | ×1.71 (191) |
| true facts | ×1.85 (191) | ×1.30 (191) | ×1.65 (191) |
| tier | ×1.77 (191) | ×1.33 (191) | ×1.68 (191) |
| category ambiguity | ×1.82 (191) | ×1.33 (191) | ×1.75 (191) |
| category blast_radius | ×2.05 (191) | ×1.37 (191) | ×1.81 (191) |
| category security | ×2.01 (191) | ×1.36 (191) | ×1.81 (191) |
| category external_impact | ×2.01 (191) | ×1.36 (191) | ×1.79 (191) |
| category cost | ×2.03 (191) | ×1.35 (191) | ×1.95 (191) |
| category latency | ×1.86 (191) | ×1.30 (191) | ×1.77 (191) |
| category novelty | ×1.98 (191) | ×1.35 (191) | ×1.90 (191) |
| category verifiability | ×1.94 (191) | ×1.35 (191) | ×1.98 (191) |
| category history | ×1.93 (106) | ×1.29 (106) | ×1.89 (106) |
| category reversibility | ×1.86 (106) | ×1.30 (106) | ×1.81 (106) |
| category silent_failure | ×1.72 (106) | ×1.27 (106) | ×1.68 (106) |

## Commission builders+reviewers cost, summed from the piece models

| formula | n | median miss | bias | ÷ stored final (95% interval) | verdict |
| --- | --- | --- | --- | --- | --- |
| stored final grade | 54 | ×1.52 | 0.935 | 1 | baseline |
| stored computed grade (no floors) | 54 | ×1.34 | 0.900 | 0.881 (0.792 to 0.965) | beats the baseline |
| no grade | 54 | ×1.59 | 0.925 | 1.04 (0.918 to 1.20) | no better than noise |
| shipped weights, rounded | 54 | ×1.29 | 0.905 | 0.850 (0.783 to 0.933) | beats the baseline |
| shipped weights, unrounded | 54 | ×1.36 | 0.918 | 0.891 (0.775 to 0.993) | beats the baseline |
| stored mean | 54 | ×1.33 | 0.907 | 0.876 (0.797 to 0.991) | beats the baseline |
| equal weights | 54 | ×1.31 | 0.904 | 0.863 (0.776 to 0.985) | beats the baseline |
| max category | 54 | ×1.47 | 0.954 | 0.966 (0.856 to 1.06) | no better than noise |
| top-2 mean | 54 | ×1.50 | 0.963 | 0.983 (0.840 to 1.09) | no better than noise |
| true facts | 54 | ×1.42 | 0.901 | 0.930 (0.816 to 1.03) | no better than noise |
| tier | 54 | ×1.47 | 0.899 | 0.963 (0.885 to 1.05) | no better than noise |
| category ambiguity | 54 | ×1.41 | 0.908 | 0.924 (0.842 to 1.03) | no better than noise |
| category blast_radius | 54 | ×1.59 | 0.908 | 1.05 (0.896 to 1.20) | no better than noise |
| category security | 54 | ×1.50 | 0.954 | 0.982 (0.883 to 1.08) | no better than noise |
| category external_impact | 54 | ×1.61 | 0.919 | 1.06 (0.922 to 1.17) | no better than noise |
| category cost | 54 | ×1.61 | 0.934 | 1.05 (0.897 to 1.16) | no better than noise |
| category latency | 54 | ×1.55 | 0.905 | 1.02 (0.887 to 1.17) | no better than noise |
| category novelty | 54 | ×1.49 | 0.903 | 0.978 (0.880 to 1.12) | no better than noise |
| category verifiability | 54 | ×1.46 | 0.915 | 0.961 (0.851 to 1.13) | no better than noise |
| category history | 25 | ×1.45 | 1.00 | 1.05 (0.874 to 1.40) | no better than noise |
| category reversibility | 25 | ×1.47 | 1.02 | 1.06 (0.857 to 1.26) | no better than noise |
| category silent_failure | 25 | ×1.40 | 1.01 | 1.01 (0.824 to 1.22) | no better than noise |

Floors lifted the grade of 53 of 191 pieces. The stored computed grade differs from the stored final grade only by them, so its ratio is what the floors do to the forecast of builders+reviewers cost (below 1: the grade predicts better without them): stored computed grade (no floors) ÷ stored final grade median miss: 0.881 (95% interval 0.792 to 0.965): beats the baseline.

### Searched weights for builders+reviewers cost

Coordinate descent over each category's weight as a multiple (0, 0.500, 1.00, 2.00, 3.00) of its unit weight (the shipped weight; for a category the shipped rubric lacks, the mean shipped weight, starting at 0), at most 3 sweeps, scored by 5-fold by commission inside each outer fold.

| predictor | n | median miss | bias | in P15–P85 |
| --- | --- | --- | --- | --- |
| searched weights (nested) | 54 | ×1.37 | 0.894 | n/a |
| stored final grade | 54 | ×1.52 | 0.935 | n/a |

searched weights (nested) ÷ stored final grade median miss: 0.901 (95% interval 0.822 to 1.07): no better than noise.

| category | shipped weight | all-data searched weight | shipped share | searched share | most picked multiple | folds picking it |
| --- | --- | --- | --- | --- | --- | --- |
| ambiguity | 0.200 | 0.100 | 0.200 | 0.138 | 3.00 | 35.2% |
| blast_radius | 0.150 | 0 | 0.150 | 0 | 2.00 | 40.7% |
| security | 0.150 | 0.150 | 0.150 | 0.207 | 1.00 | 83.3% |
| external_impact | 0.100 | 0.0500 | 0.100 | 0.0690 | 1.00 | 50.0% |
| cost | 0.0500 | 0.100 | 0.0500 | 0.138 | 1.00 | 29.6% |
| latency | 0.0500 | 0.100 | 0.0500 | 0.138 | 1.00 | 70.4% |
| novelty | 0.150 | 0.0750 | 0.150 | 0.103 | 1.00 | 74.1% |
| verifiability | 0.150 | 0.150 | 0.150 | 0.207 | 1.00 | 77.8% |
| history | 0 | 0 | 0 | 0 | 0 | 77.8% |
| reversibility | 0 | 0 | 0 | 0 | 0 | 88.9% |
| silent_failure | 0 | 0 | 0 | 0 | 0 | 79.6% |

Stability is over the 54 outer folds.

## Commission sum of piece durations, summed from the piece models

| formula | n | median miss | bias | ÷ stored final (95% interval) | verdict |
| --- | --- | --- | --- | --- | --- |
| stored final grade | 54 | ×1.64 | 1.00 | 1 | baseline |
| stored computed grade (no floors) | 54 | ×1.63 | 0.969 | 0.996 (0.836 to 1.06) | no better than noise |
| no grade | 54 | ×1.71 | 0.957 | 1.05 (0.842 to 1.26) | no better than noise |
| shipped weights, rounded | 54 | ×1.57 | 0.962 | 0.961 (0.829 to 1.08) | no better than noise |
| shipped weights, unrounded | 54 | ×1.50 | 0.994 | 0.916 (0.810 to 1.02) | no better than noise |
| stored mean | 54 | ×1.58 | 0.987 | 0.962 (0.838 to 1.04) | no better than noise |
| equal weights | 54 | ×1.52 | 0.987 | 0.928 (0.810 to 1.06) | no better than noise |
| max category | 54 | ×1.48 | 1.01 | 0.907 (0.771 to 1.02) | no better than noise |
| top-2 mean | 54 | ×1.45 | 1.04 | 0.884 (0.746 to 1.00) | no better than noise |
| true facts | 54 | ×1.65 | 0.972 | 1.01 (0.844 to 1.12) | no better than noise |
| tier | 54 | ×1.58 | 0.973 | 0.965 (0.850 to 1.15) | no better than noise |
| category ambiguity | 54 | ×1.63 | 0.936 | 0.995 (0.839 to 1.10) | no better than noise |
| category blast_radius | 54 | ×1.62 | 0.949 | 0.987 (0.813 to 1.17) | no better than noise |
| category security | 54 | ×1.74 | 1.03 | 1.06 (0.872 to 1.21) | no better than noise |
| category external_impact | 54 | ×1.70 | 0.980 | 1.04 (0.879 to 1.21) | no better than noise |
| category cost | 54 | ×1.65 | 0.975 | 1.01 (0.847 to 1.20) | no better than noise |
| category latency | 54 | ×1.66 | 0.944 | 1.02 (0.857 to 1.25) | no better than noise |
| category novelty | 54 | ×1.63 | 0.950 | 0.996 (0.857 to 1.14) | no better than noise |
| category verifiability | 54 | ×1.66 | 0.951 | 1.01 (0.853 to 1.16) | no better than noise |
| category history | 25 | ×1.50 | 1.04 | 1.03 (0.778 to 1.41) | no better than noise |
| category reversibility | 25 | ×1.45 | 1.03 | 0.996 (0.808 to 1.37) | no better than noise |
| category silent_failure | 25 | ×1.53 | 1.04 | 1.05 (0.783 to 1.28) | no better than noise |

Floors lifted the grade of 53 of 191 pieces. The stored computed grade differs from the stored final grade only by them, so its ratio is what the floors do to the forecast of sum of piece durations (below 1: the grade predicts better without them): stored computed grade (no floors) ÷ stored final grade median miss: 0.996 (95% interval 0.836 to 1.06): no better than noise.

### Searched weights for sum of piece durations

Coordinate descent over each category's weight as a multiple (0, 0.500, 1.00, 2.00, 3.00) of its unit weight (the shipped weight; for a category the shipped rubric lacks, the mean shipped weight, starting at 0), at most 3 sweeps, scored by 5-fold by commission inside each outer fold.

| predictor | n | median miss | bias | in P15–P85 |
| --- | --- | --- | --- | --- |
| searched weights (nested) | 54 | ×1.50 | 0.985 | n/a |
| stored final grade | 54 | ×1.64 | 1.00 | n/a |

searched weights (nested) ÷ stored final grade median miss: 0.915 (95% interval 0.782 to 1.01): no better than noise.

| category | shipped weight | all-data searched weight | shipped share | searched share | most picked multiple | folds picking it |
| --- | --- | --- | --- | --- | --- | --- |
| ambiguity | 0.200 | 0.400 | 0.200 | 0.410 | 3.00 | 63.0% |
| blast_radius | 0.150 | 0.0750 | 0.150 | 0.0769 | 0.500 | 48.1% |
| security | 0.150 | 0.0750 | 0.150 | 0.0769 | 0.500 | 57.4% |
| external_impact | 0.100 | 0.100 | 0.100 | 0.103 | 1.00 | 38.9% |
| cost | 0.0500 | 0 | 0.0500 | 0 | 0 | 50.0% |
| latency | 0.0500 | 0.100 | 0.0500 | 0.103 | 1.00 | 59.3% |
| novelty | 0.150 | 0.0750 | 0.150 | 0.0769 | 1.00 | 87.0% |
| verifiability | 0.150 | 0.150 | 0.150 | 0.154 | 1.00 | 90.7% |
| history | 0 | 0 | 0 | 0 | 0 | 96.3% |
| reversibility | 0 | 0 | 0 | 0 | 0 | 92.6% |
| silent_failure | 0 | 0 | 0 | 0 | 0 | 77.8% |

Stability is over the 54 outer folds.

## How many comparisons

This page makes 44 comparisons against the stored final grade at 95% with no correction for multiplicity, so about 2.20 of them could look like a win by chance alone. The weighted-mean formulas (shipped weights rounded and unrounded, stored mean, equal weights) are nearly the same number per piece, so where they win together that is one finding, not four.

## Caveat: grades also route

The final grade also picks the builder's model and effort, so a different weighting would change which model builds a piece and hence what it costs. This offline study sees only how well a grade predicts cost and time under the routing that happened; it cannot see that causal effect.
