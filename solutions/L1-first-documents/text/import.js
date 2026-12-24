// One replace-or-insert per line, in the order the lines were written: the
// last line of a player wins, and running it again changes nothing.
const writes = db.signup_log
  .find()
  .sort({ _id: 1 })
  .toArray()
  .map((line) => ({
    replaceOne: {
      filter: { _id: line.playerId },
      replacement: {
        name: line.name,
        joinedAt: line.joined,
        gold: Number(line.gold),
        premium: line.premium === "yes",
      },
      upsert: true,
    },
  }));
const result = db.players.bulkWrite(writes, { ordered: true });
print(`${result.upsertedCount} new players, ${result.modifiedCount} changed`);
