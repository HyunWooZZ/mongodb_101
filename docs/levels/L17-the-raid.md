# L17 · The Raid

> 📖 No new chapter. Your own code and notes are the book tonight.<br>
> 🎯 Quests: [L17-1](../quests/L17-1.md) 💀 · [L17-2](../quests/L17-2.md) 💀 · [L17-3](../quests/L17-3.md) 💀 · [L17-4](../quests/L17-4.md) 💀 · [L17-5](../quests/L17-5.md) 🗺️<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

Season 11 starts tonight. At 18:00 the first item goes on sale, at 19:00 everybody pays, at 20:00 the market opens, and at 21:00 the finance team wants to know who has spent what. The forecast for the servers is bad.

## What is played

There is no new code. Each fight plays a program that you wrote earlier, with more traffic and with failures that you know one by one, now together:

| Hour | Your code | What goes wrong |
|---|---|---|
| L17-1 | the drop, from L2 | two instances and the primary crash |
| L17-2 | the payments, from L6 | both secondaries, then the primary, then the new primary |
| L17-3 | the trades, from L8 | an instance with open transactions, the primary, another instance |
| L17-4 | the follower, from L11 | five restarts and two failovers |

If a fight fails, compare it with the level the code comes from: does that one still pass? Then the difference is what the combination brings. Change the code there. It is the same file.

## How failures combine

```
one failure      the primary dies   ──▶  a write is unknown  ──▶  the client asks again
two failures     ... and the instance that would have known dies, too
                                    ──▶  only the database knows what happened
```

Every safeguard you built covers one gap: a majority write survives an election, a key makes a repetition harmless, a transaction keeps two changes together, a record remembers an answer. Tonight shows whether one of them relied on another part staying alive.

## The postmortem

After a night like this, a good team writes down what happened, for those who were not there and for itself in a year:

1. **Timeline**: what happened when, as facts. `quest` prints the failures with their times, and `.quest/runs/<quest>/ledger.jsonl` holds every answer.
2. **Causes**: the conditions that made it possible, and those that kept it small. Not the person who pressed the button. If a mistake was easy to make, that is the cause.
3. **What changes**: few things, each with a name and a date.

A **decision record** does the same for a choice: the situation, what you decided, what else you considered, and what would make you decide differently. The last part is the one that is worth most later.

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **Chaos engineering** is this level as a habit: break something on purpose, in daylight, with everybody watching, before it breaks by itself at night.
- **Fewer moving parts** beat better safeguards. Before you make two systems agree in a crash, ask whether one of them could do the job.

## Official documentation

- [Production checklist](https://www.mongodb.com/docs/manual/administration/production-checklist-operations/)
