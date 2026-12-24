db.createCollection("heartbeats", {
  timeseries: { timeField: "at", metaField: "server", granularity: "seconds" },
  expireAfterSeconds: 30 * 24 * 60 * 60,
});
