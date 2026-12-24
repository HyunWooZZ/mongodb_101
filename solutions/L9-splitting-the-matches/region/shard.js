db.matches.createIndex({ region: 1 });
sh.shardCollection("studio.matches", { region: 1 });
