// Like the hashed key, and a player's matches stay together in the order of time.
db.matches.createIndex({ playerId: 1, startedAt: 1 });
sh.shardCollection("studio.matches", { playerId: 1, startedAt: 1 });
