db.matches.createIndex({ _id: "hashed" });
sh.shardCollection("studio.matches", { _id: "hashed" });
