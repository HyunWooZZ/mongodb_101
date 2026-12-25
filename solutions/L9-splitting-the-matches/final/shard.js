// Every query names the player, and thousands of players play at once.
db.matches.createIndex({ playerId: "hashed" });
sh.shardCollection("studio.matches", { playerId: "hashed" });
// The key says where the matches of a player are. This index finds the newest
// ones there without sorting (L3): that is the page players open most.
db.matches.createIndex({ playerId: 1, startedAt: -1 });
