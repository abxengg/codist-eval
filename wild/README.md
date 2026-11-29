# AI review of active projects, 2026-11-29

Step 3 of the search for real bugs in active projects (steps 1 and 2 ran only the exact checks, without the model). Codist from `main` (after v0.12.0), `qwen3.5:9b`, reviewed the last 30 commits of 4 projects, each cloned with `--depth 300`, with at most 80 minutes per project. Run with `python3 wildreview.py 30 80 jedis wiremock apollo OpenRefine`.

| project | commits read by the model | AI alarms | AI notes | minutes |
|---|---|---|---|---|
| redis/jedis | 4 of 30 | 2 | 11 | 80 (time limit) |
| wiremock/wiremock | 30 | 0 | 1 | 12 |
| apolloconfig/apollo | 30 | 5 | 5 | 80 (time limit) |
| OpenRefine/OpenRefine | 30 | 0 | 0 | 6 |

**Result: no real bug.** All 7 alarms and 17 notes were read by hand against the code; each verdict is in `ai-findings-2026-11-29.json`.

- **The alarms:** 3 say something is missing that is in another file of the same commit (a builder, an event, a caller that passes the new id). 2 call a deliberate choice a bug (an optional id kept for older servers, no timeout check, as in the rest of jedis). 1 is answered by the next line (an id check). 1 calls a security fix the bug (apollo's new empty `SecurityContext`).
- **The notes:** 10 are missing null or range checks on jedis's public methods, 2 say the commit message and the code disagree without a wrong result, and 5 are claims the code or the commit's purpose answers (a query parameter that is right, a null that the commit itself handles with a test, a "missing" bean that is a `@Service`, shared sessions that the commit sets out to restore).
- **Little to read in OpenRefine:** 27 of its last 30 commits change no Java (dependency updates, translations).
- **jedis is too big for the local model:** the model wrote nothing for 3 minutes on `CommandObjects.java` and `UnifiedJedis.java` (thousands of lines), so it read 4 of 30 commits in 80 minutes.
- **A Codist bug found by the run:** a shallow clone's oldest commit is read as adding the whole project, which gave 1,189 of the 1,436 code-check alarms (83%) ([codist-git#8](https://github.com/abxengg/codist-git/issues/8)). Of the other 247, 168 are in test files, 162 of them in jedis.

The full results (2.8 MB, every finding of the 300 commits per project) are not kept here; `ai-findings-2026-11-29.json` has the 24 findings of the model.
