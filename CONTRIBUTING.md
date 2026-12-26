# Contributing

This page is for people who build Mongo Quest. Learners do not need it.

## A level is done when CI proves it fair

- Before you build a level, write its wrong answers in the **Must fail** column of the [level map](docs/curriculum.md).
- Each wrong answer becomes a variant under `solutions/<level>/<variant>/` on the `solutions` branch. It mirrors the level's layout and is copied over it.
- `solutions/<level>/expect.txt` says what each variant must do: `<variant> <quest-id> pass|fail`. `starter` is the code as shipped.
- `scripts/verify-level.sh <level>` plays them all.

Prefer SLIs that do not depend on how fast the machine is. If a wrong variant passes now and then, change the failure or the SLI, not the target.

## Rules for levels

- **Quest IDs never change.** Learners' records and notes are keyed by them. A new quest takes the next free number.
- **One page to work from.** Every quest has a web page, `docs/quests/<ID>.md`, and `quest show` is its short version. Both are made from the level and the guide, so never edit a page: change the source and run the test below with `-update`. The goal in `level.yaml` says what happens and what must hold. A `TODO(L6-2)` marks a place and asks a question. The guide holds ideas and commands.
- **Hints and reviews live in `spoilers/`**, so nobody meets them by accident.
- **No bad habits outside the lesson.** A starter contains only the mistakes its level is about. Reference solutions are written as for work.
- **Show order with a picture** wherever the order of events is the point.
- A new kind of run is a type that implements `RunSpec`, in its own `internal/quest/actN_*.go`. Changes to such a file play only that act's levels.

## Guides

`docs/` is published at <https://hyunwoozz.github.io/mongodb_101/> by the `docs` workflow, from `main`. `quest show` links to it. A new page needs a line in `mkdocs.yml`. To see the site while you write:

```bash
pip install mkdocs-material==9.8.3
mkdocs serve
```

CI runs the commands of every tutorial as they are written (`cmd/tutorials`), right after the level itself. An error that the guide does not announce fails the check, and so does a step that shows nothing. A few words have a meaning there:

| In the guide | What CI does |
|---|---|
| `// In shell 1`, `// In shell 2`, `both shells` | types the lines into that shell |
| `read the error` | expects these lines, up to the next empty one, to fail |
| `says nothing` | accepts that these lines print nothing |
| `repeat until it says true` | runs the line again until it does |
| prose with "while it ..." between two blocks | lets the first one go on in another terminal |

MkDocs needs a blank line before a list and four spaces for a nested one; GitHub does not, so look at the page on the site.

**Pictures.** `docs/figures/*.go` draws two kinds: **order** (`New`, one row per actor, time from left to right) and **structure** (`NewMap`, one row per place or case). Red is where it goes wrong. Put a picture into the guide with an alternative text and a numbered list right below it, one item per number. A quest's page shows the pictures of the sections in its `read` list; a section that no quest reads names one with `<!-- pictures for L4-2 -->` below its heading. A picture shows the problem and the mechanism, never a quest's solution.

```bash
go test ./docs/figures -update                                 # draw the .svg files again
go test ./internal/quest -run TestQuestPages -update           # write docs/quests again
```

The tests check that nothing in a picture overlaps, that pages and pictures are current, and that a page gives away no hint. On the site, `docs/assets/pictures.js` enlarges a picture on a click and gives it the colors of the light/dark button.

## Pull requests

- Titles follow [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/), with a level or a part as scope: `feat(L6): …`, `fix(lab): …`. At most 72 characters.
- One pull request per act. Pull requests are squash-merged, so the title and description are what the history keeps.
- If a pull request changes a level and its solution, push the solution to `solutions-pr/<your branch>`, branched from `solutions`. CI uses it for that pull request, and the `solutions-pr` workflow merges it into `solutions` afterwards.
- The check `verified` must be green. `scripts/ci-levels.sh` picks the levels that a change can affect; when you change its rules, add a case to `scripts/ci-levels_test.sh`.

## Working on a Mac

The k3s lab needs Linux. For work on the engine and on levels that need only the replica set:

```bash
scripts/dev-lab.sh up                      # three members in one Docker container
make build
QUEST_DEV_LAB=1 bin/quest check L6-2
scripts/dev-lab.sh down
```

`scripts/dev-lab.sh up 2` starts a second lab beside it, for `QUEST_DEV_LAB=2`. Two checks may run at the same time only in different labs, and in different copies of the repository.

A lab needs about 1 GB of memory. `docker rmi mongo:9.0.9 mongo:8.0.40` and `docker volume rm mongoquest-versions` give the disk space back. Without a lab on your machine, play single levels in CI: `gh workflow run levels.yml --ref <branch> -f levels=<L..>`.

Members run under the same `scripts/member.sh` as in the lab, so failures work the same way. CI on k3s has the last word.
