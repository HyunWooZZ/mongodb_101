// Creates the collection for the heartbeats of the game servers.
//
// Every server sends one every 30 seconds, around the clock:
//   { at: ISODate("2026-11-01T00:00:30Z"),
//     server: { id: "s007", region: "asia" },
//     players: 61, cpu: 44, tickMs: 17 }
//
// Two things are asked of this collection: "what did server s007 do between
// one and two?", and that heartbeats disappear after 30 days.
//
// You inherited this script. It treats heartbeats like any other document,
// and they fill the disk. `quest check L12-2` runs it, and then the servers
// send their heartbeats.

// TODO(L12-2): how much of a heartbeat is new compared with the one that the
// same server sent 30 seconds before? And who deletes the old ones?
db.createCollection("heartbeats");
db.heartbeats.createIndex({ "server.id": 1, at: 1 });
