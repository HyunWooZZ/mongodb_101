# SLA, SLO, SLI: how every quest is graded

Read this before your first quest. Every mission and boss fight in Mongo Quest is graded the way production databases are judged: against explicit promises, with numbers measured from the outside.

## Three words, three different things

| Term | What it is | Who sets it | Example from L6 |
|---|---|---|---|
| **SLI** (Service Level Indicator) | A number you **measure** | The referee measures it | `lost_payments`: payments that your service confirmed and the database does not have |
| **SLO** (Service Level Objective) | The **target** for an SLI, internal to your team | Your team | `lost_payments <= 0` |
| **SLA** (Service Level Agreement) | The **promise** to another team or to the players, with consequences when broken | Agreed with whoever depends on you | "A payment that we confirmed is never lost" |

The order matters: the **SLA** is what somebody else depends on. **SLOs** are the targets that keep you inside it. **SLIs** tell you whether you meet them.

## How a quest uses them

A quest's page lists its SLOs under "You pass when", and says below why each one has its target. `quest show <id>` prints the same list in the terminal; `--full` adds the level's SLA and the reasons. `quest check <id>` plays the quest and prints what it measured next to each target.

A quest passes only when every SLO is met. `completed` is always one of them: your program must end without an error within the time limit.

Tutorials, explorations, and quizzes have no SLOs, unless they play a run. They pass when you have written your notes.

## Where the numbers come from

You never grade yourself. quest plays the game servers: it sends requests to your code and writes down every answer. While your code runs, it kills a primary, stops an instance, or asks the same thing twice. Afterwards the **referee** compares the answers with what the database holds:

- a payment that you confirmed and that is not there is **lost**;
- a payment that is there twice is a **duplicate**;
- an answer that says something else than the database is a **broken promise**;
- a request that never got an answer is counted, too.

For questions of speed the referee does not use a clock where it can count instead. How many index entries and documents a query reads is the same on every machine; how many milliseconds it takes is not.

## Why this way? / Other options

- **Why measure from outside?** Your program knows what it *thinks* it stored. A service that loses payments without noticing would report success.
- **Why zero for loss and duplicates?** One missing payment is a player who paid and got nothing. Many real SLOs are ratios instead, such as 99.9% of requests within 200 ms. That makes sense where a small miss is cheaper than perfection.
- **Why not check the code instead?** Many designs are right. What counts is what the players see, on a bad night as well.

## Further reading

- Google SRE Book, ["Service Level Objectives"](https://sre.google/sre-book/service-level-objectives/)
- Google SRE Workbook, ["Implementing SLOs"](https://sre.google/workbook/implementing-slos/)
