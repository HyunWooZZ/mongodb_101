# L22 · Somebody Is Listening

> 📖 Read first: *MongoDB: The Definitive Guide* (3rd ed.), chapter 19 "An Introduction to MongoDB Security" (TLS) and chapter 24 "Deploying MongoDB" (security)<br>
> 🎯 Quests: [L22-1](../quests/L22-1.md) 🟢 · [L22-2](../quests/L22-2.md) 🔵 · [L22-3](../quests/L22-3.md) 🗺️ · [L22-4](../quests/L22-4.md) 🧠<br>
> ▶️ Every quest has a page (linked above) with its targets, steps, pictures, and commands; `quest show` prints the short version. New to SLOs? [How grading works](../slo.md)

## The story

The auditors plug a laptop into the office network, wait for ten minutes, and put a list on the table: names, e-mail addresses, and what everybody has bought. They have not logged in anywhere. The studio wants TLS by next week, and the shop stays open.

## Core ideas

### 1. What a listener sees

Users and roles (L15) decide who may ask. They do nothing for an answer that is on its way: it travels as plain text, and every machine on the way can read it. A login does not show the password: it proves it without sending it. But everything after the login can be read, and that includes `db.createUser()` and a changed password, which are sent as they are. So create users over TLS, and change the passwords from before when you have it.

### 2. Certificates

TLS does two things, and people forget the second:

- **Nobody can read along.**
- **You know who is at the other end.** The server shows a certificate: a name, a date, and the signature of a certificate authority (CA). The client checks that it trusts the CA, that the date is good, and that the name is the one it has dialled.

Without the second, you have a private talk with whoever answered. `allowInvalidCertificates` and `allowInvalidHostnames` switch the check off. They make errors go away, and with them the reason for the whole thing.

The members of a replica set are each other's clients. Each one needs a certificate that is good for both roles (`serverAuth` and `clientAuth`), and the CA's certificate to check the others. Public authorities have begun to sign only for servers, so the members' certificates usually come from a CA of your own. If a mongod has a `CAFile`, it wants to see a certificate from every client, too, unless `allowConnectionsWithoutCertificates` is set.

### 3. Four modes

`net.tls.mode` says what a mongod accepts, and how it talks to the other members:

| Mode | Accepts plain text | Accepts TLS | To the other members |
|---|---|---|---|
| `disabled` | yes | no | plain text |
| `allowTLS` | yes | yes | plain text |
| `preferTLS` | yes | yes | TLS |
| `requireTLS` | no | yes | TLS |

Members call each other, in both directions. So two of them get along only if **each** one accepts how the other talks. Look at the table: `disabled` and `requireTLS` do not, and `allowTLS` and `requireTLS` do not either, because the first still calls in plain text. A replica set in which one half understands only plain text and the other half only TLS falls apart in the middle of the change, and none of the settings is wrong.

![Two pairs of members. allowTLS and requireTLS cannot talk in one direction; preferTLS and requireTLS can talk in both.](../figures/l22-modes.svg)

1. `allowTLS` accepts TLS, but calls others in plain text. `requireTLS` refuses that.
2. The other direction works. That is not enough.
3. `preferTLS` calls others with TLS, and `requireTLS` accepts it.
4. Both directions work. These two are neighbours.

So go by neighbours, and let everybody arrive before anybody goes on. The clients are part of everybody.

From `disabled` to `allowTLS` a member has to restart, one after the other (L18). After that, `setParameter` changes the mode while it runs: `db.adminCommand({ setParameter: 1, tlsMode: "preferTLS" })`. That is gone after a restart. **What the file says is what comes back after a power cut.**

### 4. On the disk

TLS ends where the data arrives. For the disk there are other measures:

| Measure | Helps against | Does not help against |
|---|---|---|
| Encryption of the disk or volume (LUKS, or your cloud's) | a stolen disk, a disk that is thrown away | everybody who is logged in on the machine |
| Encryption in the storage engine | the same, and copied data files | everybody who may ask the database |
| Encryption of single fields in the client | the administrators of the database, and copied backups, too | somebody who has the client's key |

The storage engine's encryption is part of the **Enterprise** edition and of Atlas. With the Community edition you encrypt the volume. Fields can be encrypted by the client with every edition, if your code does it explicitly. The automatic way needs Enterprise or Atlas (L15).

And each of them only moves the question: where is the key, who can read it, and what happens when it is lost? A key that lies beside the backup protects nothing.

## Quests

### 🟢 L22-1 Read along

Write **L22-1 Prediction** first. You need a tool that shows what goes over the network, and a replica set:

```bash
sudo apt-get update && sudo apt-get install -y tcpdump
make fleet
machine new 9.0
sudo tcpdump -i lo -A -l port 30017 | grep --line-buffered -o "[a-z.]*@example.com"
```

While it listens, in another terminal:

```bash
mongosh "mongodb://localhost:30017/studio?directConnection=true" --eval '
  db.players.insertOne({ name: "mina", email: "mina.kim@example.com" });
  db.players.findOne({ name: "mina" })'
```

Stop it with Ctrl+C. Now look at a certificate, and at what happens to somebody who does not check, or cannot:

```bash
machine certs
fleet() { kubectl -n mongo exec deploy/fleet -c fleet -- "$@"; }
fleet openssl x509 -in /machines/certs/server.pem -noout -subject -issuer -dates -ext subjectAltName,extendedKeyUsage

# Machine 3 is not a member. It gets TLS, and nothing else.
fleet sed -i "s|^net:|net:\n  tls:\n    mode: requireTLS\n    certificateKeyFile: /machines/certs/server.pem\n    CAFile: /machines/certs/ca.pem|" /machines/3/mongod.conf
machine start 3; sleep 6
ask() { fleet mongosh --quiet --port 30020 --eval 'print("in:", db.hello().ok)' "$@" 2>&1 | tail -1; }
ask                                              # plain text
ask --tls                                        # who signed this?
ask --tls --tlsCAFile /machines/certs/ca.pem     # and who are you?
ask --tls --tlsCAFile /machines/certs/ca.pem --tlsCertificateKeyFile /machines/certs/client.pem
machine stop 3
```

Write what you saw under **L22-1 Observation**, then run `quest check L22-1`.

### 🔵 L22-2 Change the locks, keep the door open

The shop is a client, too. `machine clients tls` gives it its new settings and returns when it uses them. In real life that is a deployment of every program that talks to this database, and finding them all is most of the work. `db.serverStatus().transportSecurity` counts the TLS connections by version. It does not count plain ones: compare how it grows with how `connections.totalCreated` grows. If the second is faster, somebody has been forgotten.

## What changed since the book

- **`tls` instead of `ssl`** in all options (4.2). Older articles use the old names.
- **New certificates without a restart** (5.0): `db.rotateCertificates()` reads the files again. Certificates that live for weeks are no trouble then.
- **Queryable Encryption** (7.0) can search fields that the server cannot read (L15).

## Why this way? / Other options

> 🚧 **Spoilers.** This section explains choices behind the quests. Read it after you pass them, and compare it with yours.

- **All at once, with the shop closed** is simple, and right if you may close the shop.
- **A mesh** (a proxy beside every program) encrypts everything between Kubernetes pods without touching MongoDB. The members then trust the proxies, and a program outside the mesh is outside.
- **A private network** keeps strangers out. It does not help against the colleague with the laptop. Use both.
- **Certificates as logins** (X.509) replace passwords for programs, and the key file for members.
- **An alarm on the last day of a certificate** is part of the change. An expired certificate stops new connections on a day when nobody has changed anything.

## Official documentation

- [TLS for a running cluster](https://www.mongodb.com/docs/manual/tutorial/upgrade-cluster-to-ssl/)
- [Configure mongod for TLS](https://www.mongodb.com/docs/manual/tutorial/configure-ssl/)
- [Encryption at rest](https://www.mongodb.com/docs/manual/core/security-encryption-at-rest/)
- [Queryable Encryption](https://www.mongodb.com/docs/manual/core/queryable-encryption/)
