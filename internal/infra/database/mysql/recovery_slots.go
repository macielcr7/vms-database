package mysql

// RecoverySlotBusySQL is shared by admission and the operator dashboard.
// A slot reference is retained for reuse after work completes. The slot itself
// is busy only while dispatch, capture or conversion remains outstanding.
// Aliases: recovery slot s, period p and replay r, with outer joins.
const RecoverySlotBusySQL = `s.period_id IS NOT NULL AND (p.id IS NULL OR p.status IN ('pending','scheduled','processing')
    OR r.status IN ('pending','downloading')
    OR (r.status='completed' AND r.conversion_status IN ('pending','queued','converting'))) IS TRUE`
