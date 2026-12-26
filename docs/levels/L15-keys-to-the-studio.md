# L15 · Keys to the Studio

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapter 19 "An Introduction to MongoDB Security"<br>
> 🎯 Quests: [L15-1](../quests/L15-1.md) 🟢 · [L15-2](../quests/L15-2.md) 🔵 · [L15-3](../quests/L15-3.md) 🗺️ · [L15-4](../quests/L15-4.md) 🧠<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

All teams share one password. Last week an intern in support wanted to look up a purchase and deleted forty. Next week the auditors come, and their first question will be who can read the players' addresses.

## Core ideas

### 1. Users, roles, privileges

```
user "support" ──▶ role "supportTeam" ──▶ privileges
                                          find on studio.purchases
                                          find on studio.players_support
```

- A **privilege** is a resource (a collection, a database, the cluster) together with actions (`find`, `insert`, `update`, `remove`, ...).
- A **role** is a named list of privileges, and can contain other roles.
- A **user** has roles, and logs in to the database where it was created (`authSource`).

There is no "forbidden". Whatever no role allows is refused.

A new `mongod` lets everybody in. Access control has to be switched on (`--auth`, or a key file for a replica set). The databases of the other levels run without it and listen only on localhost.

### 2. As little as possible

Start from the job, not from the role list: which collections does this team touch, and what does it do there? The answer is usually short.

| Built-in role | Reaches |
|---|---|
| `read`, `readWrite` | one whole database |
| `readWriteAnyDatabase` | everything but the system's own data |
| `clusterMonitor` | the state of the servers. No collections, but running queries and the profiler, with the values in them |
| `root` | everything |

If a team needs one collection out of ten, no built-in role fits, and you create one.

### 3. A window instead of a door

Roles end at the collection. If somebody may see some **fields** only, give them a **view**: a stored pipeline that looks like a collection.

![The support user reads a view with name and level. The view reads the collection with all fields, which the user may not read directly.](../figures/l15-view.svg)

1. Support asks the view, and gets the fields that the view shows.
2. The view reads the collection. The other fields stay behind.
3. Support asks the collection itself. No role allows that, so the answer is no.

The user needs `find` on the view, and nothing on the collection behind it. Think about whether your view says what to show, or what to hide, and what each means on the day somebody adds a field.

### 4. The other layers

Users and roles protect the front door of the server. They do not help when somebody reads the network, takes the disk, or is the administrator:

| Layer | Protects against |
|---|---|
| TLS | listening on the network |
| Encryption at rest | stolen disks and backups |
| Encryption of single fields in the client | everybody who can read the server, its administrators included |
| Auditing | nobody, but it tells you afterwards |

## Quests

### 🟢 L15-1 Who may do what?

Write **L15-1 Prediction** first. This level uses the lab's database with access control. Run `quest check L15-2` once so that it runs, then log in as its administrator:

```bash
mongosh "mongodb://quest:quest@localhost:29017/studio?authSource=admin&directConnection=true"
```

```javascript
db.createUser({ user: "visitor", pwd: "visitor", roles: ["read"] })

// Log in as the visitor, in the same shell
me = new Mongo("mongodb://visitor:visitor@localhost:29017/?authSource=studio&directConnection=true").getDB("studio")
me.runCommand({ connectionStatus: 1, showPrivileges: true }).authInfo.authenticatedUserPrivileges.length
me.purchases.findOne()
me.players.findOne()                          // is that all right?
me.purchases.deleteOne({ _id: "buy-1" })      // read the error
me.getSiblingDB("admin").system.users.findOne()

db.dropUser("visitor")
```

Write what you saw under **L15-1 Observation**, then run `quest check L15-1`.

## What changed since the book

- **Queryable Encryption** (7.0): the client encrypts a field, and the server can still find documents by it without ever seeing its value. Encrypting by hand works in every edition; the automatic kind needs MongoDB Atlas or Enterprise.
- **Single sign-on** with OpenID Connect (7.0) lets people and programs log in with an identity they already have. It is part of the Enterprise edition.

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **One user per program**, and people log in under their own names. A shared password can neither be traced nor changed without stopping everyone.
- **Certificates (X.509)** instead of passwords fit programs that already have a certificate from the platform they run on.
- **Personal data in a collection of its own**, or a database of its own, is simpler to protect than a field in the middle of everything.
- **Rights in the application** are still needed: the database knows the shop's program, not the player who uses it.

## Official documentation

- [Role-based access control](https://www.mongodb.com/docs/manual/core/authorization/)
- [Collection-level access control](https://www.mongodb.com/docs/manual/core/collection-level-access-control/)
- [Built-in roles](https://www.mongodb.com/docs/manual/reference/built-in-roles/)
- [Security checklist](https://www.mongodb.com/docs/manual/administration/security-checklist/)
