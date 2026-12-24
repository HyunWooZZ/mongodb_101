// Brings the players of the old system into studio.players.
//
// The old system exports lines into studio.signup_log, and every value is
// text:
//   { _id: 1, playerId: "p0000001", name: "Fox1234",
//     joined: "2025-03-01T10:22:00Z", gold: "31400", premium: "no" }
//
// A player can have several lines, because the export writes a new one when
// something has changed. _id counts the lines: the last one is right.
//
// studio.players must hold one document per player:
//   { _id: "p0000001", name: "Fox1234", joinedAt: <date>, gold: <integer>,
//     premium: <boolean> }
//
// `quest check L1-2` runs this script, adds more lines, and runs it again.

// TODO(L1-2): run this against the export once and read the error. What does
// insertMany do with the players after the one it could not insert? And which
// type does each field have in the database?
const players = db.signup_log.find().toArray().map((line) => ({
  _id: line.playerId,
  name: line.name,
  joinedAt: line.joined,
  gold: line.gold,
  premium: line.premium,
}));
db.players.insertMany(players);
