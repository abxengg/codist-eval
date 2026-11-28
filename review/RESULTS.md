# Review measurements

## The 120 development bugs with Codist v0.12.0, and their fixed versions, 2026-11-27 to 29

codist-review v0.14.0 (Codist v0.12.0) with codist-java at 68a400b and `qwen3.5:9b`, one reading (`-once`), the same
119 usable bugs, each from an empty store. New in this run: each **fixed version** is reviewed too (the fix committed
again on top of the bug), so every alarm on it is on code that is right; and Mockito's top-level `test/` is skipped.

| | bugs of 119 | v0.9.0 run |
|---|---|---|
| a finding within 3 lines of the bug (located, an upper bound) | 65 | 67 |
| named the bug (read against the real fix) | **45** | 49 |
| related | 10 | 12 |
| right line, wrong reason | 10 | 6 |
| named and shown as an alarm, not a note | **41** | 28 |

| Fixed versions (right code) | of 115 |
|---|---|
| with at least one alarm | 53 (69 alarms) |
| with an alarm from the model | **27** (35 alarms) |
| with an alarm from the path-count check (`… has N paths`) | 28 (34 alarms); 2 have both |

- **Alarms, not notes:** 41 of the 45 named bugs were shown as alarms, against 28 of 49. The filters of v0.14.0 keep
  the bugs the model found. Counted without labels, a located finding that is an alarm: 56 of 119 against 38; paired,
  31 both, 25 only now, 7 only before (sign test p = 0.002). Located at all: 65 against 67, the same within noise.
- **Named:** 45 against 49 is within what one reading of a small model varies: 37 bugs are named in both runs, 8
  only now, 12 only before (7 of them have no finding near the bug this time). Together 57 of 119.
- **False alarms:** the model raised an alarm on 27 of 115 versions that are right (23%). Half of all alarms on
  right code are the path-count check, which flags a long method whether or not it has a bug; it also accounts for 4
  of the 10 "right line, wrong reason" hits.
- **Not read:** the model could not read 6 bug commits and 4 fixed ones. The bugs count as missed; the fixed ones
  are left out of the 115.
- 7.7 hours of review: about 2.1 minutes a bug and 1.8 a fixed version.

Raw results: `results/real-118-qwen3.5-9b-main-2026-11-27.json`, labels
`results/labels-qwen3.5-9b-main-2026-11-27.json` (the labels of the v0.9.0 run were kept where the finding near the
bug was the same; the 22 new or changed ones were read against the fix), log of the second half
`results/real-118-main-2026-11-27.log`.

## The 120 development bugs with Codist v0.9.0, 2026-11-18

codist-review v0.13.0 with `qwen3.5:9b`, one reading (`-once`), each bug committed back into its fixed version with a
message that only names the changed files, and an empty store. 119 usable (`retel-io/ari-proxy` is gone from GitHub).

| | bugs of 119 |
|---|---|
| a finding within 3 lines of the bug (located, an upper bound) | 67 |
| named the bug (read against the real fix) | **49** |
| related | 12 |
| right line, wrong reason | 6 |
| named and shown as an alarm, not a note | 28 |

5.2 hours. The old `qwen2.5-coder:14b` run named 51 of 118, but only 25 bugs are named by both; together 75 of 119.
False alarms were not measured (that needs the fixed versions reviewed).

The first try is kept as `results/real-118-qwen3.5-9b-review-v0.13.0-leaky-message.json` and is not comparable: it
committed every bug as "Reintroduce the bug", and Codist reads commit messages. Mockito keeps tests in a top-level
`test/`, which the main-code filter does not skip; 7 located findings were in test files, none decided a label.

Raw results: `results/real-118-qwen3.5-9b-review-v0.13.0.json`, labels `results/labels-qwen3.5-9b-v0.13.0.json`,
logs `results/real-118-run.log` and `results/real-118-retry.log` (26 bugs whose fix diff failed during the first pass,
run again). Rerun with `go run ./review -once -model qwen3.5:9b -out <file> bugs-118.txt` (about 5 hours).

## A second reading, 2026-11-16

`go run ./review` compares one reading of each file with two (`review.Options{Twice: true}`), on the 10 sample bugs
(`../behaviour/bugs.txt`) with `qwen3.5:9b`, 53 minutes: 3 of 10 located with one reading, 3 of 10 with two. No gain, so the
second reading stays for high-risk commits only. The 2026-11-18 run above suggests why: a second model names
different bugs, a second reading by the same model mostly repeats the first
([codist-review#8](https://github.com/abxengg/codist-review/issues/8)).

## Callers as context, 2026-11-07

Does showing the model the code in other files that calls the changed methods help it find bugs?

Same 10 sample bugs as the behaviour experiment (`../behaviour/bugs.txt`), each committed back into its fixed version
and reviewed twice by `qwen2.5-coder:7b`, once without and once with callers (`Reviewer.Callers`). A finding within 3
lines of the bug counts as located (an upper bound).

| | bugs located |
|---|---|
| without callers | 5 of 10 |
| with callers | 4 of 10 |

The one difference (jsoup: located without, no finding with) is within run-to-run variation. No gain, so the option
stays off. Most of these bugs sit inside one method, so the sample may not be where callers matter; Spring service
code, where a changed method breaks its callers, is the place to measure it again.

Raw results: `results/callers-7b-2026-11-07.json`. Rerun with `go run ./review -model qwen2.5-coder:7b ../behaviour/bugs.txt`.
