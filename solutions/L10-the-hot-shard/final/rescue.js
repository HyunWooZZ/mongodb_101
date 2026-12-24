// The server copies the data, follows the writes that arrive meanwhile, and
// switches over in one short step.
db.guild_events.createIndex({ guildId: 1, playerId: 1 });
const result = sh.reshardCollection("studio.guild_events", { guildId: 1, playerId: 1 });
print("resharded:", result.ok);
