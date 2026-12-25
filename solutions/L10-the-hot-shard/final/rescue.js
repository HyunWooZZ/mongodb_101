// The server copies the data, follows the writes that arrive meanwhile, and
// switches over in one short step. It builds the index for the new key itself.
const result = sh.reshardCollection("studio.guild_events", { guildId: 1, playerId: 1 });
print("resharded:", result.ok);
