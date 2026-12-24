// Each condition is close to zero on a healthy evening, however busy.
const SCANS_PER_SECOND = 2;
const TRANSACTION_SECONDS = 3;
const LAG_SECONDS = 2;

function check() {
  const alerts = [];
  if (scansPerSecond() > SCANS_PER_SECOND) alerts.push("missing_index");
  if (openTransactions() > 0) alerts.push("long_transaction");
  if (lagSeconds() > LAG_SECONDS) alerts.push("replication_lag");
  return alerts;
}

function scansPerSecond() {
  const scans = () => Number(db.serverStatus().metrics.queryExecutor.collectionScans.total);
  const before = scans();
  sleep(1000);
  return scans() - before;
}

// A forgotten transaction runs nothing, so only idle sessions show it.
function openTransactions() {
  return db
    .getSiblingDB("admin")
    .aggregate([
      { $currentOp: { allUsers: true, idleSessions: true } },
      { $match: { "transaction.timeOpenMicros": { $gt: TRANSACTION_SECONDS * 1e6 } } },
    ])
    .toArray().length;
}

function lagSeconds() {
  const members = rs.status().members;
  const primary = members.find((m) => m.stateStr === "PRIMARY");
  const behind = members.filter((m) => m.stateStr === "SECONDARY").map((m) => (primary.optimeDate - m.optimeDate) / 1000);
  return Math.max(...behind);
}
