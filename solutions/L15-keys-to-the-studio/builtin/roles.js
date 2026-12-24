// Built-in roles only: they end at the database, not at the collection.
db.createView("players_support", "players", [{ $project: { name: 1, level: 1 } }]);
db.createUser({ user: "shop", pwd: "shop-secret", roles: [{ role: "readWrite", db: "studio" }] });
db.createUser({ user: "support", pwd: "support-secret", roles: [{ role: "read", db: "studio" }] });
db.createUser({ user: "analytics", pwd: "analytics-secret", roles: [{ role: "read", db: "studio" }] });
db.createUser({ user: "operator", pwd: "operator-secret", roles: [{ role: "clusterMonitor", db: "admin" }] });
