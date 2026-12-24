// Hides the e-mail address, and forgets the other secret.
db.createView("players_support", "players", [{ $unset: "email" }]);

const on = (collection, ...actions) => ({ resource: { db: "studio", collection }, actions });
const teams = {
  shop: [on("purchases", "find", "insert")],
  support: [on("purchases", "find"), on("players_support", "find")],
  analytics: [on("purchases", "find")],
};
for (const [team, privileges] of Object.entries(teams)) {
  db.createRole({ role: team + "Team", privileges, roles: [] });
  db.createUser({ user: team, pwd: team + "-secret", roles: [team + "Team"] });
}
// Made for this job: the state of the server, and no documents.
db.createUser({ user: "operator", pwd: "operator-secret", roles: [{ role: "clusterMonitor", db: "admin" }] });
