// Every query names the player, and thousands of players play at once.
db.matches.createIndex({ playerId: "hashed" });
sh.shardCollection("studio.matches", { playerId: "hashed" });
