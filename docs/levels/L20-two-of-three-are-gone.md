# L20 · Two of Three Are Gone

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapter 10 "Setting Up a Replica Set" (how to design a set) and chapter 13 "Administration" (forcing a reconfiguration)<br>
> 🎯 Quests: [L20-1](../quests/L20-1.md) 🟢 · [L20-2](../quests/L20-2.md) 💀 · [L20-3](../quests/L20-3.md) 🗺️ · [L20-4](../quests/L20-4.md) 🧠<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

The studio has two data centers. Two members stand in the first one, one in the second, because the first had more room. At 02:10 a pipe bursts above the first. Machine 2 is dry, healthy, and has every payment, and the shop is closed.

## Core ideas

### 1. The configuration

`rs.conf()` is a document that all members share: who belongs to the replica set, who may vote, and who should preferably be primary.

```javascript
{ _id: "fleet", version: 1, members: [
  { _id: 0, host: "localhost:30017", votes: 1, priority: 1 }, ... ] }
```

`rs.add()`, `rs.remove()`, and `rs.reconfig()` change it. The primary takes the change, and a majority has to agree. One voting member can come or go at a time, so that the old majority and the new one always have a member in common. That is what keeps two primaries apart.

### 2. No majority, no primary

Machine 2 cannot know whether the others are dead, or whether only the line between them is. In the second case they are two of three, have a primary, and take payments at this moment. So a member that sees no majority does not become primary, however good its data is.

![Machine 2 alone in its data center in two cases: the other two are dead, or only the line is cut and they go on. What machine 2 sees is the same.](../figures/l20-split.svg)

1. The others are dead. Machine 2 sees one of three and only reads.
2. Only the line is cut. The other two are a majority, have a primary, and take payments at this moment.
3. Machine 2 sees exactly what it saw in the first case. So it must do the same.

That is right, and tonight it is in your way. No program can decide which of the two it is. A person can: somebody goes and looks.

### 3. Force

`rs.reconfig(config, { force: true })` makes a member accept a configuration without asking anybody. It is for this one case, and you should know what you give up:

- **Payments may be lost, confirmed ones too.** `w: "majority"` promises that two of three members have a payment. If those two were machines 0 and 1, it is gone. In the quest machine 2 had caught up. On your night, compare with what the bank says.
- **There may be two truths.** If the others live after all, and cannot hear machine 2, they still have a majority of the old configuration, and a primary. Make sure that they are off, and stay off, before you force anything.

So, before the command:

1. Somebody has **seen** that the others are off. A primary that still answers anywhere means: no force.
2. Make a copy of the survivor, at least a snapshot of its disk. It is the only one.
3. Save the old configuration (`rs.conf()`).
4. A person starts it. Force has no place in a script that starts by itself.
5. Look at the survivor's own entry. If it was the far-away member with `priority: 0`, nobody in the new set could become primary, and the command is refused.

If the others come back and reach machine 2, they see a configuration with a much higher version that does not contain them, and step aside. What only they knew does not come with them. Shut them down all the same, as soon as you can.

And the programs still have the lost machines in their connection strings. As long as one address is right they find the others, but nobody should have to rely on that.

### 4. New members

A new member is empty, and has to copy everything first (L19). What if it gets a vote on the first day?

![Two ways to bring in empty members. With a vote from the start, no write can be confirmed until they have copied everything; without one, machine 2 confirms writes all the time.](../figures/l20-votes.svg)

1. Two empty members have a vote at once. A majority is two of three, and only one member has data, so nobody can confirm a payment.
2. The members are added without counting, and copy.
3. Each one gets its vote when it has caught up. At no moment is there a majority without data.

`rs.add()` takes care of that: a new member counts only when it has caught up. A **forced** configuration does not: whoever is in it with a vote counts at once. Force as little as you can, with the members that are there, and let the others in through the front door.

### 5. Members of every kind

| Setting | What the member does | For |
|---|---|---|
| `priority: 0` | never becomes primary | a machine that is far away or slow |
| `hidden: true` (with `priority: 0`) | clients do not see it | reports, backups |
| `secondaryDelaySecs` (hidden, `priority: 0`, `votes: 0`) | stays behind on purpose. With a vote, a majority might have to wait for it | mistakes (L16) |
| `votes: 0` | copies and does not vote | more than seven members |
| an arbiter | votes and has no data | hardly ever, see below |

An **arbiter** makes a majority for the election, and cannot confirm a write. With a primary, a secondary, and an arbiter, one lost machine leaves you with a primary whose majority writes wait for ever.

What counts is where the majority is when a data center is gone. With two data centers, one of them always holds it, and losing that one stops you. It takes a third place, if only for one member.

## Quests

### 🟢 L20-1 Change a machine

Write **L20-1 Prediction** first. Then:

```bash
make fleet
machine new 9.0
machine start 3
mongosh "mongodb://localhost:30017,localhost:30018,localhost:30019,localhost:30020/studio?replicaSet=fleet"
```

```javascript
who = () => rs.status().members.map(m => m.name + " " + m.stateStr)
rs.conf().members.map(m => ({ host: m.host, votes: m.votes, priority: m.priority }))
db.events.insertMany([...Array(20000).keys()].map(k => ({ k, text: "x".repeat(2000) }))).acknowledged

rs.add("localhost:30020")
who()                         // run it a few times

// Does the new member have a vote yet? rs.conf() does not tell, but this does.
db.getSiblingDB("local").system.replset.findOne().members.every(m => !m.newlyAdded)   // repeat until it says true

// Two at a time? Read the error.
two = rs.conf(); two.members = two.members.slice(0, 2); rs.reconfig(two)

// The old machine 1 leaves.
rs.remove("localhost:30018")
who()
```

Write what you saw under **L20-1 Observation**, then run `quest check L20-1`.

## What changed since the book

- **One voting member at a time** (4.4): `rs.reconfig()` refuses larger steps, unless it is forced.
- **New members wait for their vote by themselves** (5.0). Before that you had to add them with `votes: 0` and `priority: 0`, and change it later.
- **`rs.reconfigForPSASet()`** (5.0) exists because an arbiter in a set of three is so easy to get wrong.

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **Three data centers**, with members 2-2-1 or 1-1-1, survive the loss of any one of them without anybody getting up. That is cheaper than practising for this night.
- **Four members** need three for a majority, and can lose one, like three members. The fourth is another copy, and not another failure that you survive.
- **Restore a backup** into a new replica set if no member survived, or if what is left cannot be trusted. You lose what came after the backup.
- **Practise.** A runbook that nobody has tried is a story. Try it on a copy, with somebody who did not write it.

## Official documentation

- [Reconfigure a replica set with unavailable members](https://www.mongodb.com/docs/manual/tutorial/reconfigure-replica-set-with-unavailable-members/)
- [replSetReconfig](https://www.mongodb.com/docs/manual/reference/command/replSetReconfig/)
- [Replica sets across data centers](https://www.mongodb.com/docs/manual/core/replica-set-architecture-geographically-distributed/)
- [Arbiters](https://www.mongodb.com/docs/manual/core/replica-set-arbiter/)
