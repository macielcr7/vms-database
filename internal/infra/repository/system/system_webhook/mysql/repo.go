package mysql

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("system_webhook")}
}

func (r *Repository) ListWebhookEndpoints(ctx context.Context, filter portssystem.ListWebhookEndpointsFilter) ([]domainsystem.WebhookEndpoint, error) {
	query := `
SELECT
  e.id, e.name, e.description, e.url, e.status, e.bearer_token, e.secret, e.timeout_seconds, e.retry_max_attempts, e.retry_backoff_seconds, e.min_severity,
  COALESCE(stats.success_count_24h, 0), COALESCE(stats.failed_count_24h, 0),
  last_delivery.status, last_delivery.attempted_at, last_delivery.error_message,
  e.created_at, e.updated_at
FROM system_webhook_endpoints e
LEFT JOIN (
  SELECT
    endpoint_id,
    SUM(CASE WHEN status = 'success' AND attempted_at >= UTC_TIMESTAMP() - INTERVAL 1 DAY THEN 1 ELSE 0 END) AS success_count_24h,
    SUM(CASE WHEN status = 'failed' AND attempted_at >= UTC_TIMESTAMP() - INTERVAL 1 DAY THEN 1 ELSE 0 END) AS failed_count_24h
  FROM system_webhook_deliveries
  WHERE endpoint_id IS NOT NULL
  GROUP BY endpoint_id
) stats ON stats.endpoint_id = e.id
LEFT JOIN (
  SELECT d1.endpoint_id, d1.status, d1.attempted_at, d1.error_message
  FROM system_webhook_deliveries d1
  INNER JOIN (
    SELECT endpoint_id, MAX(id) AS max_id
    FROM system_webhook_deliveries
    WHERE endpoint_id IS NOT NULL
    GROUP BY endpoint_id
  ) latest ON latest.endpoint_id = d1.endpoint_id AND latest.max_id = d1.id
) last_delivery ON last_delivery.endpoint_id = e.id`
	args := make([]any, 0, 1)
	if filter.Status != nil {
		query += ` WHERE e.status = ?`
		args = append(args, *filter.Status)
	}
	query += ` ORDER BY e.updated_at DESC, e.id DESC`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domainsystem.WebhookEndpoint, 0)
	for rows.Next() {
		item, scanErr := scanWebhookEndpoint(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repository) ListActiveWebhookDispatchTargets(ctx context.Context) ([]domainsystem.WebhookDispatchTarget, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT
  id, name, url, timeout_seconds, retry_max_attempts, retry_backoff_seconds, min_severity, bearer_token, secret
FROM system_webhook_endpoints
WHERE status = ?
ORDER BY updated_at DESC, id DESC
`, domainsystem.WebhookEndpointStatusActive)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domainsystem.WebhookDispatchTarget, 0)
	for rows.Next() {
		item, scanErr := scanWebhookDispatchTarget(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repository) GetWebhookDispatchTarget(ctx context.Context, endpointID uint64) (domainsystem.WebhookDispatchTarget, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT
  id, name, url, timeout_seconds, retry_max_attempts, retry_backoff_seconds, min_severity, bearer_token, secret
FROM system_webhook_endpoints
WHERE id = ?
`, endpointID)
	return scanWebhookDispatchTarget(row)
}

func (r *Repository) CreateWebhookEndpoint(ctx context.Context, p domainsystem.WebhookEndpointParams) (domainsystem.WebhookEndpoint, error) {
	res, err := r.db.ExecContext(ctx, `
INSERT INTO system_webhook_endpoints (
  name, description, url, status, bearer_token, secret, timeout_seconds, retry_max_attempts, retry_backoff_seconds, min_severity
) VALUES (
  ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
)
`,
		p.Name,
		nullString(p.Description),
		p.URL,
		p.Status,
		nullString(p.BearerToken),
		nullString(p.Secret),
		p.TimeoutSeconds,
		p.RetryMaxAttempts,
		p.RetryBackoffSeconds,
		p.MinSeverity,
	)
	if err != nil {
		if mysqldb.IsDuplicateKeyErr(err) {
			return domainsystem.WebhookEndpoint{}, portscommon.ErrConflict
		}
		return domainsystem.WebhookEndpoint{}, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return domainsystem.WebhookEndpoint{}, err
	}
	return r.getWebhookEndpoint(ctx, uint64(id))
}

func (r *Repository) UpdateWebhookEndpoint(ctx context.Context, endpointID uint64, p portssystem.UpdateWebhookEndpointParams) (domainsystem.WebhookEndpoint, error) {
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		current, err := getWebhookEndpointForUpdate(ctx, tx, endpointID)
		if err != nil {
			return err
		}

		bearerToken := current.bearerToken
		switch {
		case p.ClearBearerToken:
			bearerToken = nil
		case p.BearerToken != nil:
			bearerToken = p.BearerToken
		}

		secret := current.secret
		switch {
		case p.ClearSecret:
			secret = nil
		case p.Secret != nil:
			secret = p.Secret
		}

		_, err = tx.ExecContext(ctx, `
UPDATE system_webhook_endpoints
SET name = ?, description = ?, url = ?, status = ?, bearer_token = ?, secret = ?, timeout_seconds = ?, retry_max_attempts = ?, retry_backoff_seconds = ?, min_severity = ?, updated_at = UTC_TIMESTAMP()
WHERE id = ?
`,
			p.Name,
			nullString(p.Description),
			p.URL,
			p.Status,
			nullString(bearerToken),
			nullString(secret),
			p.TimeoutSeconds,
			p.RetryMaxAttempts,
			p.RetryBackoffSeconds,
			p.MinSeverity,
			endpointID,
		)
		if err != nil && mysqldb.IsDuplicateKeyErr(err) {
			return portscommon.ErrConflict
		}
		return err
	})
	if err != nil {
		return domainsystem.WebhookEndpoint{}, err
	}
	return r.getWebhookEndpoint(ctx, endpointID)
}

func (r *Repository) DeleteWebhookEndpoint(ctx context.Context, endpointID uint64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM system_webhook_endpoints WHERE id = ?`, endpointID)
	if err != nil {
		return false, err
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return rowsAffected > 0, nil
}

type deliveryStore interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) mysqldb.RowScanner
}

func (r *Repository) RecordWebhookDelivery(ctx context.Context, p portssystem.RecordWebhookDeliveryParams) (domainsystem.WebhookDelivery, error) {
	return recordWebhookDelivery(ctx, r.db, p)
}

func recordWebhookDelivery(ctx context.Context, db deliveryStore, p portssystem.RecordWebhookDeliveryParams) (domainsystem.WebhookDelivery, error) {
	attemptNumber := p.AttemptNumber
	if attemptNumber == 0 {
		attemptNumber = 1
	}
	maxAttempts := p.MaxAttempts
	if maxAttempts == 0 || maxAttempts < attemptNumber {
		maxAttempts = attemptNumber
	}

	res, err := db.ExecContext(ctx, `
INSERT INTO system_webhook_deliveries (
  endpoint_id, endpoint_name, endpoint_url, endpoint_scope, alert_id, webhook_event,
  status, http_status, duration_ms, error_message, retry_of_delivery_id, attempt_number,
  max_attempts, retry_backoff_seconds, next_attempt_at, retry_claimed_at, payload_json, attempted_at
) VALUES (
  ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
)
`,
		nullUint64Ptr(p.EndpointID),
		p.EndpointName,
		p.EndpointURL,
		p.EndpointScope,
		p.AlertID,
		p.WebhookEvent,
		p.Status,
		nullUint32Ptr(p.HTTPStatus),
		p.DurationMs,
		nullString(p.ErrorMessage),
		nullUint64Ptr(p.RetryOfDeliveryID),
		attemptNumber,
		maxAttempts,
		p.RetryBackoffSeconds,
		nullTimePtr(p.NextAttemptAt),
		sql.NullTime{},
		nullString(p.PayloadJSON),
		p.AttemptedAt.UTC(),
	)
	if err != nil {
		return domainsystem.WebhookDelivery{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domainsystem.WebhookDelivery{}, err
	}
	return getWebhookDelivery(ctx, db, uint64(id))
}

func (r *Repository) GetWebhookDelivery(ctx context.Context, deliveryID uint64) (domainsystem.WebhookDelivery, error) {
	return getWebhookDelivery(ctx, r.db, deliveryID)
}

func (r *Repository) ListWebhookDeliveries(ctx context.Context, filter portssystem.ListWebhookDeliveriesFilter) ([]domainsystem.WebhookDelivery, error) {
	conditions := make([]string, 0, 3)
	args := make([]any, 0, 5)
	if filter.EndpointID != nil {
		conditions = append(conditions, "endpoint_id = ?")
		args = append(args, *filter.EndpointID)
	}
	if filter.Status != nil {
		conditions = append(conditions, "status = ?")
		args = append(args, *filter.Status)
	}
	if filter.WebhookEvent != nil {
		conditions = append(conditions, "webhook_event = ?")
		args = append(args, *filter.WebhookEvent)
	}

	query := `
SELECT
  id, endpoint_id, endpoint_name, endpoint_url, endpoint_scope, alert_id, webhook_event,
  status, http_status, duration_ms, error_message, retry_of_delivery_id, attempt_number,
  max_attempts, retry_backoff_seconds, next_attempt_at, retry_claimed_at, payload_json, attempted_at, created_at
FROM system_webhook_deliveries`
	if len(conditions) > 0 {
		query += ` WHERE ` + strings.Join(conditions, ` AND `)
	}
	query += ` ORDER BY attempted_at DESC, id DESC LIMIT ? OFFSET ?`
	args = append(args, filter.Limit, filter.Offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domainsystem.WebhookDelivery, 0)
	for rows.Next() {
		item, scanErr := scanWebhookDelivery(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

type webhookEndpointRow struct {
	domainsystem.WebhookEndpoint
	bearerToken *string
	secret      *string
}

func (r *Repository) getWebhookEndpoint(ctx context.Context, endpointID uint64) (domainsystem.WebhookEndpoint, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT
  e.id, e.name, e.description, e.url, e.status, e.bearer_token, e.secret, e.timeout_seconds, e.retry_max_attempts, e.retry_backoff_seconds, e.min_severity,
  COALESCE(stats.success_count_24h, 0), COALESCE(stats.failed_count_24h, 0),
  last_delivery.status, last_delivery.attempted_at, last_delivery.error_message,
  e.created_at, e.updated_at
FROM system_webhook_endpoints e
LEFT JOIN (
  SELECT
    endpoint_id,
    SUM(CASE WHEN status = 'success' AND attempted_at >= UTC_TIMESTAMP() - INTERVAL 1 DAY THEN 1 ELSE 0 END) AS success_count_24h,
    SUM(CASE WHEN status = 'failed' AND attempted_at >= UTC_TIMESTAMP() - INTERVAL 1 DAY THEN 1 ELSE 0 END) AS failed_count_24h
  FROM system_webhook_deliveries
  WHERE endpoint_id IS NOT NULL
  GROUP BY endpoint_id
) stats ON stats.endpoint_id = e.id
LEFT JOIN (
  SELECT d1.endpoint_id, d1.status, d1.attempted_at, d1.error_message
  FROM system_webhook_deliveries d1
  INNER JOIN (
    SELECT endpoint_id, MAX(id) AS max_id
    FROM system_webhook_deliveries
    WHERE endpoint_id IS NOT NULL
    GROUP BY endpoint_id
  ) latest ON latest.endpoint_id = d1.endpoint_id AND latest.max_id = d1.id
) last_delivery ON last_delivery.endpoint_id = e.id
WHERE e.id = ?
`, endpointID)
	item, err := scanWebhookEndpointRow(row)
	if err != nil {
		return domainsystem.WebhookEndpoint{}, err
	}
	return item.WebhookEndpoint, nil
}

func getWebhookEndpointForUpdate(ctx context.Context, tx *mysqldb.Tx, endpointID uint64) (webhookEndpointRow, error) {
	row := tx.QueryRowContext(ctx, `
SELECT
  id, name, description, url, status, bearer_token, secret, timeout_seconds, retry_max_attempts, retry_backoff_seconds, min_severity,
  0 AS success_count_24h, 0 AS failed_count_24h,
  NULL AS last_delivery_status, NULL AS last_delivery_attempted_at, NULL AS last_error_message,
  created_at, updated_at
FROM system_webhook_endpoints
WHERE id = ?
FOR UPDATE
`, endpointID)
	return scanWebhookEndpointRow(row)
}

func getWebhookDelivery(ctx context.Context, db deliveryStore, deliveryID uint64) (domainsystem.WebhookDelivery, error) {
	row := db.QueryRowContext(ctx, `
SELECT
  id, endpoint_id, endpoint_name, endpoint_url, endpoint_scope, alert_id, webhook_event,
  status, http_status, duration_ms, error_message, retry_of_delivery_id, attempt_number,
  max_attempts, retry_backoff_seconds, next_attempt_at, retry_claimed_at, payload_json, attempted_at, created_at
FROM system_webhook_deliveries
WHERE id = ?
`, deliveryID)
	return scanWebhookDelivery(row)
}

// ClaimDueWebhookDelivery reserves one retry and reports whether an expired claim was reclaimed.
func (r *Repository) ClaimDueWebhookDelivery(ctx context.Context, lease time.Duration) (domainsystem.WebhookDelivery, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domainsystem.WebhookDelivery{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	var id uint64
	var previousClaim sql.NullTime
	err = tx.QueryRowContext(ctx, `
SELECT id, retry_claimed_at
FROM system_webhook_deliveries
WHERE status = 'failed'
  AND next_attempt_at <= UTC_TIMESTAMP()
  AND (retry_claimed_at IS NULL OR retry_claimed_at <= UTC_TIMESTAMP() - INTERVAL ? SECOND)
ORDER BY next_attempt_at ASC, id ASC
LIMIT 1
FOR UPDATE
`, int64(lease/time.Second)).Scan(&id, &previousClaim)
	if errors.Is(err, sql.ErrNoRows) {
		return domainsystem.WebhookDelivery{}, false, nil
	}
	if err != nil {
		return domainsystem.WebhookDelivery{}, false, err
	}

	// Use the database clock and the stored DATETIME precision for the ownership check.
	if _, err := tx.ExecContext(ctx, `
UPDATE system_webhook_deliveries
SET retry_claimed_at = UTC_TIMESTAMP()
WHERE id = ?
`, id); err != nil {
		return domainsystem.WebhookDelivery{}, false, err
	}
	item, err := getWebhookDelivery(ctx, tx, id)
	if err != nil {
		return domainsystem.WebhookDelivery{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return domainsystem.WebhookDelivery{}, false, err
	}
	return item, previousClaim.Valid, nil
}

// FinalizeWebhookDeliveryRetry completes an owned retry and atomically records its outcome.
// A nil outcome clears a retry for an unusable delivery without recording a new attempt.
func (r *Repository) FinalizeWebhookDeliveryRetry(ctx context.Context, id uint64, claimedAt time.Time, lease time.Duration, outcome *portssystem.RecordWebhookDeliveryParams) (domainsystem.WebhookDelivery, error) {
	if outcome == nil {
		return domainsystem.WebhookDelivery{}, finalizeWebhookDeliveryRetry(ctx, r.db, id, claimedAt, lease)
	}

	var item domainsystem.WebhookDelivery
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		if err := finalizeWebhookDeliveryRetry(ctx, tx, id, claimedAt, lease); err != nil {
			return err
		}
		params := *outcome
		params.RetryOfDeliveryID = &id
		var err error
		item, err = recordWebhookDelivery(ctx, tx, params)
		return err
	})
	if err != nil {
		return domainsystem.WebhookDelivery{}, err
	}
	return item, nil
}

func finalizeWebhookDeliveryRetry(ctx context.Context, db deliveryStore, id uint64, claimedAt time.Time, lease time.Duration) error {
	res, err := db.ExecContext(ctx, `
UPDATE system_webhook_deliveries
SET next_attempt_at = NULL, retry_claimed_at = NULL
WHERE id = ?
  AND retry_claimed_at = ?
  AND retry_claimed_at > UTC_TIMESTAMP() - INTERVAL ? SECOND
  AND next_attempt_at IS NOT NULL
`, id, claimedAt.UTC(), int64(lease/time.Second))
	if err != nil {
		return err
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return portscommon.ErrConflict
	}
	return nil
}

func scanWebhookEndpoint(row rowScanner) (domainsystem.WebhookEndpoint, error) {
	item, err := scanWebhookEndpointRow(row)
	if err != nil {
		return domainsystem.WebhookEndpoint{}, err
	}
	return item.WebhookEndpoint, nil
}

func scanWebhookEndpointRow(row rowScanner) (webhookEndpointRow, error) {
	var (
		item                    webhookEndpointRow
		description             sql.NullString
		status                  string
		bearerToken             sql.NullString
		secret                  sql.NullString
		minSeverity             string
		lastDeliveryStatus      sql.NullString
		lastDeliveryAttemptedAt sql.NullTime
		lastErrorMessage        sql.NullString
	)
	if err := row.Scan(
		&item.ID,
		&item.Name,
		&description,
		&item.URL,
		&status,
		&bearerToken,
		&secret,
		&item.TimeoutSeconds,
		&item.RetryMaxAttempts,
		&item.RetryBackoffSeconds,
		&minSeverity,
		&item.SuccessCount24h,
		&item.FailedCount24h,
		&lastDeliveryStatus,
		&lastDeliveryAttemptedAt,
		&lastErrorMessage,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return webhookEndpointRow{}, portscommon.ErrNotFound
		}
		return webhookEndpointRow{}, err
	}
	if description.Valid {
		value := description.String
		item.Description = &value
	}
	item.Status = domainsystem.WebhookEndpointStatus(status)
	item.MinSeverity = domainsystem.AlertSeverity(minSeverity)
	if bearerToken.Valid {
		value := bearerToken.String
		item.HasBearerToken = true
		item.bearerToken = &value
	}
	if secret.Valid {
		value := secret.String
		item.HasSecret = true
		item.secret = &value
	}
	if lastDeliveryStatus.Valid {
		value := domainsystem.WebhookDeliveryStatus(lastDeliveryStatus.String)
		item.LastDeliveryStatus = &value
	}
	if lastDeliveryAttemptedAt.Valid {
		value := lastDeliveryAttemptedAt.Time.UTC()
		item.LastDeliveryAttemptedAt = &value
	}
	if lastErrorMessage.Valid {
		value := lastErrorMessage.String
		item.LastErrorMessage = &value
	}
	return item, nil
}

func scanWebhookDispatchTarget(row rowScanner) (domainsystem.WebhookDispatchTarget, error) {
	var (
		item        domainsystem.WebhookDispatchTarget
		minSeverity string
		bearerToken sql.NullString
		secret      sql.NullString
	)
	if err := row.Scan(
		&item.EndpointID,
		&item.Name,
		&item.URL,
		&item.TimeoutSeconds,
		&item.RetryMaxAttempts,
		&item.RetryBackoffSeconds,
		&minSeverity,
		&bearerToken,
		&secret,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainsystem.WebhookDispatchTarget{}, portscommon.ErrNotFound
		}
		return domainsystem.WebhookDispatchTarget{}, err
	}
	item.Scope = domainsystem.WebhookDeliveryScopeManaged
	item.MinSeverity = domainsystem.AlertSeverity(minSeverity)
	if bearerToken.Valid {
		value := bearerToken.String
		item.BearerToken = &value
	}
	if secret.Valid {
		value := secret.String
		item.Secret = &value
	}
	return item, nil
}

func scanWebhookDelivery(row rowScanner) (domainsystem.WebhookDelivery, error) {
	var (
		item              domainsystem.WebhookDelivery
		endpointID        sql.NullInt64
		scope             string
		status            string
		httpStatus        sql.NullInt64
		errorMessage      sql.NullString
		retryOfDeliveryID sql.NullInt64
		nextAttemptAt     sql.NullTime
		retryClaimedAt    sql.NullTime
		payloadJSON       sql.NullString
	)
	if err := row.Scan(
		&item.ID,
		&endpointID,
		&item.EndpointName,
		&item.EndpointURL,
		&scope,
		&item.AlertID,
		&item.WebhookEvent,
		&status,
		&httpStatus,
		&item.DurationMs,
		&errorMessage,
		&retryOfDeliveryID,
		&item.AttemptNumber,
		&item.MaxAttempts,
		&item.RetryBackoffSeconds,
		&nextAttemptAt,
		&retryClaimedAt,
		&payloadJSON,
		&item.AttemptedAt,
		&item.CreatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainsystem.WebhookDelivery{}, portscommon.ErrNotFound
		}
		return domainsystem.WebhookDelivery{}, err
	}
	if endpointID.Valid {
		value := uint64(endpointID.Int64)
		item.EndpointID = &value
	}
	item.EndpointScope = domainsystem.WebhookDeliveryScope(scope)
	item.Status = domainsystem.WebhookDeliveryStatus(status)
	if httpStatus.Valid {
		value := uint32(httpStatus.Int64)
		item.HTTPStatus = &value
	}
	if errorMessage.Valid {
		value := errorMessage.String
		item.ErrorMessage = &value
	}
	if retryOfDeliveryID.Valid {
		value := uint64(retryOfDeliveryID.Int64)
		item.RetryOfDeliveryID = &value
	}
	if nextAttemptAt.Valid {
		value := nextAttemptAt.Time.UTC()
		item.NextAttemptAt = &value
	}
	if retryClaimedAt.Valid {
		value := retryClaimedAt.Time.UTC()
		item.RetryClaimedAt = &value
	}
	if payloadJSON.Valid {
		value := payloadJSON.String
		item.PayloadJSON = &value
	}
	return item, nil
}

func nullString(value *string) sql.NullString {
	if value == nil || strings.TrimSpace(*value) == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: strings.TrimSpace(*value), Valid: true}
}

func nullUint64Ptr(value *uint64) sql.NullInt64 {
	if value == nil || *value == 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*value), Valid: true}
}

func nullUint32Ptr(value *uint32) sql.NullInt64 {
	if value == nil || *value == 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*value), Valid: true}
}

func nullTimePtr(value *time.Time) sql.NullTime {
	if value == nil || value.IsZero() {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: value.UTC(), Valid: true}
}
