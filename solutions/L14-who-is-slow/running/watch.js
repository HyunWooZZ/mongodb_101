// Only looks at what runs at this moment.
function check() {
  const running = db.getSiblingDB("admin").aggregate([{ $currentOp: { allUsers: true } }, { $match: { active: true, ns: /^studio/ } }]).toArray();
  const alerts = [];
  if (running.some((op) => op.planSummary === "COLLSCAN")) alerts.push("missing_index");
  if (running.some((op) => op.transaction && op.secs_running > 3)) alerts.push("long_transaction");
  return alerts;
}
