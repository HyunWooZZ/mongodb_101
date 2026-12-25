// Lists what support may see, so that a new secret field stays secret.
db.createView("players_support", "players", [{ $project: { name: 1, level: 1 } }]);

const on = (collection, ...actions) => ({ resource: { db: "studio", collection }, actions });
const teams = {
  shop: [on("purchases", "find", "insert")],
  support: [on("purchases", "find"), on("players_support", "find")],
  analytics: [on("purchases", "find")],
};
for (const [team, privileges] of Object.entries(teams)) {
  db.createRole({ role: team + "Team", privileges, roles: [] });
  // Lab only: at work no password is in a file. Ask for it (passwordPrompt()),
  // or read it from a secret store.
  db.createUser({ user: team, pwd: team + "-secret", roles: [team + "Team"] });
}
// Made for this job: the state of the servers. It cannot read collections, but
// it does see running queries and profiler entries, with the values in them.
db.createUser({ user: "operator", pwd: "operator-secret", roles: [{ role: "clusterMonitor", db: "admin" }] });
