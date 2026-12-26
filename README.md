# Mongo Quest

Learn MongoDB by keeping a game studio's operational database correct while it fails around you.

You join **Partition Studio** as the owner of its operational database: players, inventories, matches, and payments. quest plays the game servers and sends requests to your code, while it injects real failures: the primary crashes, a member falls behind, a request arrives twice. A referee compares every answer you gave with what the database holds, and grades you against explicit SLOs.

- **Book + today's practice.** Levels follow *MongoDB: The Definitive Guide* (3rd ed.), then add what changed since.
- **You write the code, without AI.** Java where application code is the lesson, `mongosh` scripts where the database is. Starters have `TODO`s with questions; hints point to concepts, never to answers.
- **Real failures, real replica set.** MongoDB 9.0 runs on k3s, and boss fights kill `mongod` while your code runs.

A sibling of [Kafka Quest](https://github.com/HyunWooZZ/kafka_101) and [Spark Quest](https://github.com/HyunWooZZ/spark_101).

All 22 levels are playable. For each one, CI has shown on a real cluster that the starter and the wrong answers fail and that the reference solution passes. The [level map](docs/curriculum.md) lists what each level teaches and which wrong answers it rejects.

## Start

1. Open this repository in **GitHub Codespaces** (Code → Codespaces → Create), on the 4-core machine.
2. Wait for the setup to finish.
3. In the terminal:

```bash
quest doctor     # is the lab healthy?
quest status     # levels and progress
quest show       # what to do now
```

`quest show` says what counts as passing and what to do, step by step, and links to the quest's web page: the same steps with pictures, commands, and background. Then run `quest check <quest>`.

## Commands

| Command | What it does |
|---|---|
| `quest status` | Levels, quests, score |
| `quest show [id]` | A quest on one screen, and a link to its web page; without an ID, the quest you are on. `--full` adds the reading, the prediction's question, the SLA, and why each SLO has its target |
| `quest check <id>` | Build, run, inject failures, and grade |
| `quest hint <id>` | Reveal the next hint (costs points when you pass) |
| `quest reset <level>` | Restore a level's starter code (`--notes` resets notes too) |
| `quest doctor` | Diagnose the lab |
| `quest pledge` | Declare a no-AI run (shown as a badge) |
| `quest save` | Commit your record (`record/`) to push to your own fork |
| `make up` / `make down` / `make status` | Start, delete, inspect the lab |
| `make fleet`, `machine …` | Start and use Act 6's simulated machines, for a tutorial |
| `make stop` | Stop what only some levels need (Act 3's cluster, L13's search, Act 6's machines) and free its memory. `quest check` starts it again |

Grading happens on your machine, and nothing is sent anywhere.

## Guides and design

**Guides:** <https://hyunwoozz.github.io/mongodb_101/> (also in [`docs/`](docs/levels/)). Read them there, outside the Codespace, to save its hours.

[How it works](docs/design.md) · [Level map](docs/curriculum.md) · 한국어: [설계](docs/ko/design.md), [레벨 맵](docs/ko/curriculum.md)

Reference solutions live on the `solutions` branch. Look only after you pass. To work on Mongo Quest itself, see [CONTRIBUTING](CONTRIBUTING.md).
