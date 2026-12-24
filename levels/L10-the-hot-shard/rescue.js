// Spreads the events of the world guild over both shards.
//
// studio.guild_events is sharded by { guildId: 1 }. That was fine while all
// guilds were small. Since the season started, seven of ten events belong to
// "guild-world", and one shard has to take them all.
//
//   { _id: "live-3-0000017", guildId: "guild-world", playerId: "p0000042",
//     kind: "raid", note: "..." }
//
// You inherited this plan: copy everything into a new collection with a
// better key, and then swap the two.
//
// `quest check L10-2` runs this script on the mongos while the game goes on
// writing events.

// TODO(L10-2): the game writes an event while the copy runs. In which
// collection is it afterwards?
db.guild_events_new.drop();
sh.shardCollection("studio.guild_events_new", { guildId: 1, playerId: 1 });
db.guild_events.aggregate([{ $merge: { into: "guild_events_new" } }]);
db.guild_events_new.renameCollection("guild_events", true); // replaces the old one
