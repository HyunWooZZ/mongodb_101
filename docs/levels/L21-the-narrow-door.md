# L21 · The Narrow Door

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapter 21 "Setting Up MongoDB in Production" and chapter 24 "Deploying MongoDB"<br>
> 🎯 Quests: [L21-1](../quests/L21-1.md) 🟢 · [L21-2](../quests/L21-2.md) 🔵 · [L21-3](../quests/L21-3.md) 🔵 · [L21-4](../quests/L21-4.md) 🗺️ · [L21-5](../quests/L21-5.md) 🧠<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

At 20:00 the season starts, and everybody opens the friend list. The service has four instances, the query is an index lookup, and the server is bored. And yet the log is full of refused connections, and the team on call cannot even get in with a shell to look.

## Core ideas

### 1. What a connection costs

A connection is not only a line. The server keeps a thread and memory for it, up to 1 MB when it is busy. Opening one takes several round trips, and more with TLS and a login. That is often more than the query it is opened for.

So a server has a limit, `net.maxIncomingConnections`. Whoever comes after that is refused, and it does not matter who it is: a program, another member of the replica set, or you. Each client also has one or two connections to **every** member just to watch how it is.

`db.serverStatus().connections` tells how many there are (`current`), how many have ever been opened (`totalCreated`), and how many were refused (`rejected`).

### 2. One client, one pool

A `MongoClient` is not a connection. It is a **pool**: it opens connections when they are needed, lends them out for one operation, and keeps them for the next. It is made for many threads. A program has one, from its start to its end.

![A timeline of three requests and a pool of two connections. The third request waits until the first one gives its connection back.](../figures/l21-pool.svg)

1. Request 1 borrows a connection for one operation.
2. Request 2 borrows the other one.
3. Request 3 finds none free. It waits in your program, and the server does not notice.
4. Request 1 gives its connection back, and request 3 gets it.

The pool grows up to `maxPoolSize`, 100 by default, **per client and per member**. The server sees the sum of all instances. Four instances that are busy at the same moment may open 400.

### 3. How many are enough?

An operation occupies a connection for as long as it takes. So:

> connections that are busy = operations per second × seconds per operation

1,000 operations per second of 20 ms each keep 20 connections busy, whatever the machine is. This is Little's law. More connections than that do not make anything quicker. They move the queue from your program, where it costs nothing, into the server, where it costs memory and threads.

So there are two limits, and you choose between them:

- **from below**: the work to do, divided by the time you have for it;
- **from above**: what the server can take, minus what is not yours (other members, monitoring, a shell for the worst night), divided by the number of instances, minus the two with which each instance only watches the server.

If the lower limit is above the upper one, no pool size helps. Then the operation has to get quicker, or the server larger.

Whoever finds the pool empty waits in line. Decide how long (`maxWaitTime` in Java, `waitQueueTimeoutMS` elsewhere): long enough for a crowd at eight o'clock, and shorter than the patience of whoever is waiting for you.

### 4. The configuration file

A mongod that is started without a file runs, and that is the trouble with it. What the file has to say:

| Setting | Without it |
|---|---|
| `security.authorization`, `security.keyFile` | everybody who reaches the port may do everything |
| `net.bindIp` | only localhost, which is safe. `0.0.0.0` and `bindIpAll` mean every address the machine has |
| `storage.wiredTiger.engineConfig.cacheSizeGB` | half of the memory above 1 GB, and at least 256 MB. That is a good value, and more is rarely better. In a container mongod may take the wrong memory for its own, so say it |
| `net.maxIncomingConnections` | 40% of the files that the operating system lets it open. If you ask for more than that, mongod ignores your number |
| `systemLog.logRotate: reopen` | when it is told to rotate, mongod renames its log itself, which is what `logrotate` does, too |

The cache is not all that mongod needs. Connections, sorts, aggregations, and index builds take their memory beside it, and the operating system wants to keep files in memory, too. A mongod that grows beyond its container's limit is killed, and on a bad day that is the primary at 20:00.

A **key file** is a password that the members share. It proves who belongs to the replica set, and it switches on access control. Certificates (L22) do the same and can be taken back one by one.

### 5. Below the database

mongod checks its machine when it starts, and complains. Few people read it:

```javascript
db.adminCommand({ getLog: "startupWarnings" }).log.map(l => JSON.parse(l).msg)
```

| What | Why |
|---|---|
| XFS for the data | WiredTiger has had trouble with EXT4 |
| at least 64,000 open files (`ulimit -n`) | every connection and every collection's file is one |
| transparent huge pages **on** for MongoDB 8.0 and later, on x86 and ARM | its memory allocator is made for them. Until 7.0 the advice was the opposite, and most articles still say so. Three more settings belong to it, see the page on the memory allocator |
| `vm.swappiness` at 1 | a database that is swapped out is slower than one that is off |
| NUMA interleaved | otherwise one half of the memory is full while the other is empty |
| clocks in step (NTP) | logs, elections, and you compare times |
| the data on a disk of its own | a full log must not stop the shop |

## Quests

### 🟢 L21-1 Who is connected?

Write **L21-1 Prediction** first. Then:

```bash
make fleet
machine new 9.0
mongosh "mongodb://localhost:30017/studio?directConnection=true"
```

```javascript
doors = () => { const c = db.serverStatus().connections; return { now: c.current, opened: c.totalCreated, refused: c.rejected, left: c.available } }
doors()

// Who are they? Programs that say their name are easier to find.
db.getSiblingDB("admin").aggregate([
  { $currentOp: { allUsers: true, idleConnections: true } }, { $match: { connectionId: { $exists: true } } },
  { $group: { _id: { $ifNull: ["$appName", "$clientMetadata.driver.name", "(no name)"] }, n: { $sum: 1 } } }, { $sort: { n: -1 } }]).toArray()

// A client for every request ...
before = doors()
for (let i = 0; i < 20; i++) new Mongo("mongodb://localhost:30017/?directConnection=true").getDB("studio").friends.findOne()
doors()

// ... and one client for all of them
before = doors()
for (let i = 0; i < 20; i++) db.friends.findOne()
doors()
```

Write what you saw under **L21-1 Observation**, then run `quest check L21-1`.

### 🔵 L21-3 A server like the others

`quest check` starts a new server with your file and tries it out: it knocks without a password, from outside, and it takes the log away. If mongod does not start, you see the last lines it said.

## What changed since the book

- **Transparent huge pages** (8.0): the advice has turned around, see above.
- **A limit for each operation from the client** (`timeoutMS` in the drivers): one time for waiting in line, sending, and reading together. The Java driver still calls it experimental.
- **`connections.rejected`**: the server counts whom it has refused.

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **Fewer, larger instances** need fewer connections than many small ones. With hundreds of small ones, a pool of 2 is already a crowd.
- **Backpressure**: a service that takes no more requests than it can work on keeps the queue out of the database. `Requests.serve` does it with its number of threads.
- **The server queues, too**: it lets a limited number of operations read and write at the same time. More connections only make that queue longer.
- **A larger cache** is worth it as long as the data that is used every day does not fit (L14). After that, memory buys nothing.

## Official documentation

- [Connection pools](https://www.mongodb.com/docs/manual/administration/connection-pool-overview/)
- [Configuration file options](https://www.mongodb.com/docs/manual/reference/configuration-options/)
- [Production notes](https://www.mongodb.com/docs/manual/administration/production-notes/)
- [Memory allocator and huge pages](https://www.mongodb.com/docs/manual/administration/tcmalloc-performance/)
- [ulimit settings](https://www.mongodb.com/docs/manual/reference/ulimit/)
