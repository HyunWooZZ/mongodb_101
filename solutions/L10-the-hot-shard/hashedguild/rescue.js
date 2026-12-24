db.guild_events.createIndex({ guildId: "hashed" });
sh.reshardCollection("studio.guild_events", { guildId: "hashed" });
