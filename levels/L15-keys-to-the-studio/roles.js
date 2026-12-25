// Creates the users of the four teams that work with the database studio.
// quest logs in as each of them: user "shop", password "shop-secret", and so
// on, with authSource=studio.
//
//   shop       stores purchases and reads them. Never changes or deletes one.
//   support    reads purchases, and looks up players in players_support: name
//              and level, but no e-mail address and no password hash.
//   analytics  reads purchases. Changes nothing, not even with $out.
//   operator   looks at the state of the server. Reads no data, creates no
//              users.
//
// You inherited this file. "One role for all, nobody complains."
//
// `quest check L15-2` runs it as an administrator, on a database without any
// users or roles for the teams.

// TODO(L15-2): list for each team the collections and the actions it needs.
// What can a member of the shop's team do with this role?
//
// Lab only: at work no password is in a file. Ask for it (passwordPrompt()),
// or read it from a secret store. Keep these here, so that quest can log in.
for (const team of ["shop", "support", "analytics", "operator"]) {
  db.createUser({
    user: team,
    pwd: team + "-secret",
    roles: [{ role: "readWriteAnyDatabase", db: "admin" }],
  });
}
