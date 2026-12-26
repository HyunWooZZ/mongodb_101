# Mongo Quest

Learn MongoDB by keeping a game studio's operational database correct while it fails around you.

You join **Partition Studio** as the owner of its operational database: players, inventories, matches, and payments. quest plays the game servers and sends requests to your code, while it injects real failures: the primary crashes, a member falls behind, a request arrives twice. A referee compares every answer you gave with what the database holds, and grades you against explicit SLOs.

- **Book + today's practice.** Levels follow *MongoDB: The Definitive Guide* (3rd ed.), then add what changed since.
- **You write the code, without AI.** Java where application code is the lesson, `mongosh` scripts where the database is. Starters have `TODO`s with questions; hints point to concepts, never to answers.
- **Real failures, real replica set.** MongoDB 9.0 runs on k3s, and boss fights kill `mongod` while your code runs.

## Start

1. Open the [repository](https://github.com/HyunWooZZ/mongodb_101) in **GitHub Codespaces** (Code → Codespaces → Create), on the 4-core machine.
2. Wait for the setup to finish.
3. In the terminal:

```bash
quest doctor     # is the lab healthy?
quest status     # levels and progress
quest show       # what to do now
```

`quest show` says what counts as passing and what to do, step by step, and links to the quest's web page: the same steps with pictures, commands, and background. Then run `quest check <quest>`. New to SLOs? [How grading works](slo.md). All commands are in the [README](https://github.com/HyunWooZZ/mongodb_101#commands).

!!! tip "Save your Codespaces hours"
    Read the guides here, outside the Codespace, and stop it when you are not running quests.

## Levels

| Level | Book or topic |
|---|---|
| [L1 First Documents](levels/L1-first-documents.md) | Ch. 1-4 |
| [L2 The Limited Drop](levels/L2-the-limited-drop.md) | Ch. 3 |
| [L3 The Slow Lobby](levels/L3-the-slow-lobby.md) | Ch. 5-6 |
| [L4 The Endless Backpack](levels/L4-the-endless-backpack.md) | Ch. 9 |
| [L5 Season Rankings](levels/L5-season-rankings.md) | Ch. 7 |
| [L6 The Primary Is Gone](levels/L6-the-primary-is-gone.md) | Ch. 10-13, 20 |
| [L7 Yesterday's Balance](levels/L7-yesterdays-balance.md) | Ch. 11-12 |
| [L8 The Trade](levels/L8-the-trade.md) | Ch. 8 |
| [L9 Splitting the Matches](levels/L9-splitting-the-matches.md) | Ch. 14-16 |
| [L10 The Hot Shard](levels/L10-the-hot-shard.md) | Ch. 17 |
| [L11 Follow the Changes](levels/L11-follow-the-changes.md) | Change streams |
| [L12 A Million Heartbeats](levels/L12-a-million-heartbeats.md) | Time series collections |
| [L13 Find My Friend](levels/L13-find-my-friend.md) | Full-text and vector search |
| [L14 Who Is Slow?](levels/L14-who-is-slow.md) | Ch. 18, 22 |
| [L15 Keys to the Studio](levels/L15-keys-to-the-studio.md) | Ch. 19 |
| [L16 The Dropped Collection](levels/L16-the-dropped-collection.md) | Ch. 23 |
| [L18 Nobody Notices](levels/L18-nobody-notices.md) | Ch. 13, 24 |
| [L19 Too Late to Catch Up](levels/L19-too-late-to-catch-up.md) | Ch. 11, 13 |
| [L20 Two of Three Are Gone](levels/L20-two-of-three-are-gone.md) | Ch. 10, 11, 13 |
| [L21 The Narrow Door](levels/L21-the-narrow-door.md) | Ch. 21, 24 |
| [L22 Somebody Is Listening](levels/L22-somebody-is-listening.md) | Ch. 19, 24 |
| [L17 The Raid](levels/L17-the-raid.md) | All of it |

What each level teaches and which wrong answers it rejects: [Level map](curriculum.md). How it is built: [Design](design.md). 한국어: [레벨 맵](ko/curriculum.md) · [설계](ko/design.md)
