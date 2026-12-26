# Design

> A learning game: you own the operational database of a game studio, and keep its data correct while real failures are injected.<br>
> As of 2026-12. MongoDB 9.0, checked against the official manual and against a running cluster.

## 1. Principles

1. **Book + today's practice.** Levels follow *MongoDB: The Definitive Guide* (3rd ed., 2019, MongoDB 4.2) and add what changed since: the majority write concern default (5.0), time series collections, resharding, config shards, and self-managed search.
2. **Graded by a ledger, not by feel.** quest plays the game clients. It records every request it sent and every answer your code gave, then compares them with what the database holds.
3. **Numbers that repeat.** SLOs use counts that do not depend on how busy the machine is: acknowledged writes that are gone, items sold twice, documents examined per document returned, shards a query touched. Latency is shown, and graded only with a wide margin.
4. **Failures are injected, not described.** `mongod` processes are killed while your code runs.
5. **You write the code, without AI.** Starter code with `TODO` questions, hints that point to concepts, reference solutions on another branch.
6. **A level exists only if it can fail.** Before a level is built, its wrong answers are written down. CI plays them: the starter and every wrong variant must fail, and the reference must pass.

## 2. How it fits together

```
quest (game clients) ── requests on stdin ──▶ your program ── driver ──▶ MongoDB on k3s
   │   ▲                                          │                       ▲
   │   └────────── answers on stdout ─────────────┘                       │
   │                                                                      │
   ├── ledger: every request and every answer                             │
   ├── chaos: kill mongod, hold it down, let it return ────────────────────┤
   └── referee: ledger vs. database, explain plans, shard statistics ─────┘
                       │
                SLIs vs. SLOs → score (record/)
```

Two kinds of learner work:

| Kind | You write | quest does |
|---|---|---|
| `service` | A Java program that answers requests | Runs one or more instances, sends requests, injects failures, compares answers with the database |
| `script` | A `mongosh` script: indexes, pipelines, shard keys, roles | Prepares data, runs your script, plays a fixed workload, and measures what the server did |

Java is used where application code is the lesson (races, retries, sessions, transactions, change streams). Where the lesson is the database itself, a `mongosh` script keeps Java out of the way.

## 3. Lab

| Piece | Choice | Why |
|---|---|---|
| Cluster | k3s through k3d with host networking, in Codespaces and GitHub Actions | Same as Kafka Quest. A dead node refuses connections, as in production |
| MongoDB | Official `mongo:9.0.9` image, plain StatefulSets | MongoDB's operator offers replica sets only for Community (its `type` field allows just `ReplicaSet`, checked in 1.17.0). Percona's operator shards, but its default image is Percona Server 8.3 |
| Addresses | Members share the host network: `localhost:27017`, `27018`, `27019` | Drivers connect to the names in the replica set config, so those names must work inside pods and on the host alike |
| Supervisor | `scripts/member.sh` runs `mongod` and restarts it when it dies | `mongod` as PID 1 ignores SIGSTOP from inside its container, and a container that crashes repeatedly runs into Kubernetes' restart back-off |
| Optional pieces | Started only by levels that need them (`needs:`) | A sharded cluster and a search server do not have to run for every level |

The optional pieces so far: `sharded` (two shards and a mongos, about 670 MB), `search` (a `mongod` with users and `mongot`, about 700 MB), and `fleet` (Act 6).

The **fleet** is five simulated machines in one container, each with a `mongod`, a configuration file, and a service manager. A command, `machine`, stops, starts, wipes, and upgrades them. Act 6 is about breaking and rebuilding replica sets, and none of it may reach the replica set that the other levels use. MongoDB 8.0's `mongod` is copied in beside 9.0's, so that an upgrade is a real one.

### Making failures fair

Measured on `mongo:9.0.9` with three members: freeze both secondaries for 4 seconds, SIGKILL the primary, thaw the secondaries.

| Write concern | Old primary | Acknowledged | Lost |
|---|---|---|---|
| `w: 1` | held down until the election is over | 1,578 | **329** |
| `w: "majority"` | held down until the election is over | 496 | **0** |
| `w: 1` | restarted at once | 1,547 | **6** |

Traps that came out of trying it:

- **A crashed primary that returns at once** (last row) is back before the election, so the others can still copy from it, and a wrong answer nearly passes. The supervisor keeps a crashed member down until quest has seen a new primary.
- **A frozen secondary still receives.** The members above ran in separate containers. In the lab they share the host's network, where the kernel buffers far more: the primary kept sending its oplog into the sockets of the frozen members, and they read all of it when they woke up. `w: 1` lost 0 of 5,000 payments and passed. So boss fights crash the secondaries instead: what a dead process had not read is gone. The same answer then lost 981 of 5,000.
- **A crashed program leaves its transactions open.** In L8 an instance dies while its transactions hold popular wallets. The server clears them up after 60 seconds by default, and the reference solution stood still for 87 seconds. quest sets the limit to 5 seconds while the service runs, and the guide explains why.

- **A member's state is old news.** Members ask each other how they are every 2 seconds. Right after a restart `rs.status()` still showed the state before it, and the same upgrade script passed or failed by chance. `machine stop` now returns only when the others have noticed.
- **A secondary can copy from a secondary.** L7 locks one of them, as a backup does. When the other one happened to copy from it, both stood still. No majority confirmed any gold, so no balance could be out of date, and the starter passed with 0 stale reads instead of about 450. quest now locks a secondary that nobody copies from. Before it goes on, it checks that a majority still confirms writes and that the locked member does not get them. If that fails, it grades nothing.
- **The oplog is trimmed every 5 minutes**, and only up to the last checkpoint. For a member to fall off it within a quest, L19 sets both to a second.
- **Time that does not depend on the machine.** L21 makes every read take 50 ms with a fail point. How many connections the work needs is then arithmetic, and the same everywhere.

## 4. Grading

Each level has an **SLA**, a promise to another team, and each quest has **SLOs** on SLIs the referee measures. Quest types are tutorial 🟢, mission 🔵, boss fight 💀, quiz 🧠, and exploration 🗺️. Hints cost points, down to a quarter of the score. Your best score is kept.

An answer has three outcomes: acknowledged, refused, or unknown. A write whose connection died may or may not be stored, so the referee never counts an unknown answer as lost. In the majority run above, 497 documents were stored for 496 acknowledgements.

## 5. Learning flow

Every quest has a web page ([example](quests/L6-2.md)), and `quest show` prints its short version: what passes, what to do in numbered steps, then the pictures, the commands, and the background. Both are made from `level.yaml`, the starter, and the guide, so they cannot drift from what `quest check` grades. Guides hold ideas and pictures. Where the order of events is the point, a picture has one row per actor and time from left to right; where the point is what is where, it has one row per place or case. Numbers in it are explained by the list below it, and red is where it goes wrong. A picture shows the problem, not a quest's solution. Hints and reviews live in `spoilers/`, so nobody meets an answer by accident.

## 6. Continuous integration

CI is where levels are verified. A fast job (Go, Java, scripts) runs first. Then one job per affected act starts the lab once and plays that act's levels in it, and runs the commands of their guides as a learner would type them. `scripts/ci-levels.sh` decides which levels a change can affect. Reference solutions live on the `solutions` branch. A pull request merges only when the levels it affects have been played and passed.

## 7. Decisions

| Decision | Choice | Alternatives |
|---|---|---|
| Engine | Go, forked from Kafka Quest | A shared module for all quest repositories: `level` and `run` differ almost completely, so there is little to share |
| Learner languages | Java and `mongosh` | Java only: index and aggregation levels would be about builders. Node.js only: a second runtime beside the studio's Java |
| Run definitions | Each run kind has its own fields, decoded strictly | One struct for every kind, as in Kafka Quest, where most fields mean nothing for most quests |
| Guides | Markdown in `docs/`, published with MkDocs Material | Markdown in the repository only: no search, and no menu of levels |
| Story | Partition Studio's operational database | A new world: the link to Kafka Quest's change data capture level would be lost |

## Sources

- [MongoDB 9.0 release notes](https://www.mongodb.com/docs/manual/release-notes/9.0/)
- [Rollbacks during replica set failover](https://www.mongodb.com/docs/manual/core/replica-set-rollbacks/)
- [Write concern](https://www.mongodb.com/docs/manual/reference/write-concern/)
- [MongoDB Controllers for Kubernetes 1.17.0](https://github.com/mongodb/mongodb-kubernetes/releases/tag/1.17.0)
- [Percona Operator for MongoDB 1.24.0](https://github.com/percona/percona-server-mongodb-operator/releases/tag/v1.24.0)
