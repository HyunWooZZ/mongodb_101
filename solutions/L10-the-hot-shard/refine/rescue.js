// The key gets a second field, and nothing is rewritten: the balancer can
// now divide the large guild and move a part of it.
db.guild_events.createIndex({ guildId: 1, playerId: 1 });
db.adminCommand({ refineCollectionShardKey: "studio.guild_events", key: { guildId: 1, playerId: 1 } });
