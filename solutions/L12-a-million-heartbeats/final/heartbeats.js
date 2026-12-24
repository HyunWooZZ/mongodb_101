db.createCollection("heartbeats", {
  timeseries: { timeField: "at", metaField: "server", granularity: "seconds" },
  expireAfterSeconds: 30 * 24 * 60 * 60,
});
// The built-in index is on the whole meta field. Questions name the ID.
db.heartbeats.createIndex({ "server.id": 1, at: 1 });
