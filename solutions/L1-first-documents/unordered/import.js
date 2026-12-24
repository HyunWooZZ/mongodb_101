const players = db.signup_log.find().sort({ _id: 1 }).toArray().map((line) => ({
  _id: line.playerId,
  name: line.name,
  joinedAt: new Date(line.joined),
  gold: Long.fromString(line.gold),
  premium: line.premium === "yes",
}));
try {
  db.players.insertMany(players, { ordered: false });
} catch (e) {
  if (e.code !== 11000) throw e;
}
