// The studio's watchman: check() looks at the replica set and returns the
// names of the problems it finds, or an empty list.
//
//   "missing_index"      queries read whole collections
//   "long_transaction"   a transaction is open for more than 3 seconds
//   "replication_lag"    a secondary is more than 2 seconds behind
//
// You inherited this file. The previous owner's idea: when something is
// wrong, there are more operations than usual.
//
// `quest check L14-2` plays an evening with quiet times, a rush, and
// incidents, and calls check() two or three times in each. A call may take a
// few seconds. db is the database studio, on the primary.

function check() {
  const alerts = [];
  // TODO(L14-2): Friday night brings five times the queries, and all is well.
  // Which numbers of the server change only when something is wrong?
  const before = db.serverStatus().opcounters.query;
  sleep(1000);
  const perSecond = db.serverStatus().opcounters.query - before;
  if (perSecond > 500) alerts.push("missing_index");
  return alerts;
}
