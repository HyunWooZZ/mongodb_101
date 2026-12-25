# L18 · Nobody Notices

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapter 13 "Administration" (replica sets) and chapter 24 "Deploying MongoDB"<br>
> 🎯 Quests: L18-1 🟢 · L18-2 🔵 · L18-3 💀 · L18-4 🗺️ · L18-5 🧠<br>
> ▶️ `quest show` is the page to work from. This guide holds the ideas and the commands it refers to.

## The story

The shop's servers need a new version of MongoDB. The last upgrade was done at four in the morning, with the shop closed, and took until nine. This time the studio plays in twelve time zones, and there is no four in the morning. The script from last time is still there.

## Core ideas

### 1. Two of three

A write is safe when a majority of the voting members has it (L6). With three members that is two. So **one** machine may be missing at any moment, and nobody notices. Not one for now, and another because "it will be back in a second".

```
machine 0   ████████████████████████████████
machine 1   ████░░░░░░▒▒████████████████████    ░ off   ▒ up, but copying what it missed
machine 2   ████████████░░░░░░▒▒████████████
                      ▲
                      only one machine is left with all the data
```

A machine that has started is not a machine that is back. mongod boots, reads its files, and then copies what it has missed.

### 2. A clean stop

In L6 the primary was killed, and the others needed about ten seconds to be sure. A clean stop (`SIGTERM`, `systemctl stop`) is different: the primary steps down first and asks an up-to-date secondary to take over at once. `rs.stepDown()` does the same without stopping anything.

Then mongod waits, 15 seconds by default, so that clients can finish and move away, and only then does it end. (The lab waits 2.)

Every election interrupts all writes for a moment, however well it goes. One is needed, because the primary has to be upgraded, too. More are a sign of a bad order.

### 3. A rolling upgrade

One machine after the other, the primary last. Between two machines the replica set has to be whole again. How does a script know?

- **Not from the clock.** `sleep 60` is a guess about a machine you have not met yet.
- **Not from the port alone.** mongod answers long before it has caught up.
- **From the member's state.** `rs.status()` names the state of every member, and the time of the last operation it has applied (`optimeDate`).

Be careful whom you ask. The members tell each other how they are every 2 seconds. Right after a restart, the primary can still show you how the machine was **before** it. The machine itself knows better: ask it with `db.hello()`.

And a script that waits needs an end: what does it do if the state never comes? Going on is the worst answer.

Two things come before the first machine: look up whether your programs' drivers know the new version, and do the whole upgrade once on a staging system, with your programs running.

### 4. Programs and data formats

A new version brings new data formats, and the old version cannot read them. So MongoDB separates the two steps. The **feature compatibility version** (FCV) says which formats may be used, and it stays where it is when you install a new program.

| Program | FCV | Go back to 8.0? |
|---|---|---|
| 8.0 and 9.0 mixed | 8.0 | yes, machine by machine |
| 9.0 everywhere | 8.0 | yes, machine by machine |
| 9.0 everywhere | 9.0 | not directly: mongod 8.0 refuses to start with this data. First everything that only 9.0 knows has to be removed, and the FCV set back |

Run the new program with the old formats for a while, until you no longer want to go back. Then raise the FCV: `db.adminCommand({ setFeatureCompatibilityVersion: "9.0", confirm: true })`. Only one major version at a time: a replica set on 7.0 has to become 8.0 first, FCV included.

The way back is a promise of these two versions, not of every pair. Read the downgrade page of your version before you count on it.

### 5. Who does the work

What your script does is what a Kubernetes operator does when you change the version in a file, and what a hosted service does in your maintenance window. They restart in the right order and wait for the right state. They do not know that tonight is the season's final, that your program has no retries, or that a query is slower with the new version.

## Quests

### 🟢 L18-1 One machine at a time

Write **L18-1 Prediction** first. Act 6 has five simulated machines of its own, so that nothing you do here touches the other levels. Start them, and make a replica set of the first three:

```bash
make fleet
machine new 9.0
machine status
```

The shop, in one terminal. It prints a line whenever a payment took longer than a second:

```bash
mongosh "mongodb://localhost:30017,localhost:30018,localhost:30019/studio?replicaSet=fleet"
```

```javascript
for (let i = 0; i < 4000; i++) {
  const start = Date.now()
  try { db.payments.insertOne({ n: i }) } catch (e) { print("failed:", e.message) }
  if (Date.now() - start > 1000) print(i, "took", Date.now() - start, "ms")
  sleep(20)
}
```

And in another one, while it runs:

```bash
machine stop 1        # a secondary: does the shop notice?
machine start 1; sleep 10
machine stop 0        # the primary, cleanly
machine start 0; sleep 10
machine stop 1        # and now two at once
machine stop 2
machine status
machine start 1
machine start 2
```

Write what you saw under **L18-1 Observation**, then run `quest check L18-1`.

### 🔵 L18-2 From eight to nine

Your script runs on the machines, with `machine` and `mongosh` at hand. `quest check` starts with three fresh machines each time, so you cannot break anything.

## What changed since the book

- **A quiet period before the end** (5.0): a mongod that is told to stop waits, so that clients can finish and move away.
- **`confirm: true`** (7.0): changing the FCV needs it, so that nobody does it by accident.
- **From 8.0 straight to 9.0**: 8.1 to 8.3 are minor releases in between, and you may skip them. You may not skip a major one.

## Why this way? / Other options

- **The primary last** costs one election. Taking it first costs two or more, because the machine that takes over has its own turn still to come.
- **A new replica set beside the old one**, filled by copying, lets you switch over in one moment and go back in one moment. It needs twice the machines, and an answer to what happens with writes during the switch.
- **More members** (five) allow for one machine in maintenance and one failure at the same time. With three, maintenance is the time when a failure stops the shop.
- **Two of five at once** is safe for writes, and uses up all of your reserve while it lasts.

## Official documentation

- [Upgrade a replica set to 9.0](https://www.mongodb.com/docs/manual/release-notes/9.0-upgrade-replica-set/)
- [Maintenance on replica set members](https://www.mongodb.com/docs/manual/tutorial/perform-maintence-on-replica-set-members/)
- [setFeatureCompatibilityVersion](https://www.mongodb.com/docs/manual/reference/command/setFeatureCompatibilityVersion/)
- [Replica set elections](https://www.mongodb.com/docs/manual/core/replica-set-elections/)
