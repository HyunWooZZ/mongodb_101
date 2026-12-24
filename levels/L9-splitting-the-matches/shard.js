// Spreads studio.matches over the shards of the cluster.
//
// A match:
//   { _id: "m-00000017", playerId: "p0000042", region: "asia", result: "win",
//     startedAt: ISODate("2026-11-20T18:00:00Z"), replay: "..." }
// The game writes a match when it starts, and reads matches with the queries
// in queries.json next to this file.
//
// You inherited this script. The previous owner's idea: "The latest matches
// are what everybody looks at, so shard by time."
//
// `quest check L9-2` fills the collection, runs this script on the mongos,
// waits for the balancer, and then writes tonight's matches.

// TODO(L9-2): a match starts now. Which shard gets it, and which one gets the
// next? And how does the mongos know where a player's matches are?
db.matches.createIndex({ startedAt: 1 });
sh.shardCollection("studio.matches", { startedAt: 1 });
