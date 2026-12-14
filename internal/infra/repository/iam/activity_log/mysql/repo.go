package mysql

import (
	"context"
	"database/sql"
	"strings"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("iam_activity_log")}
}

func (r *Repository) CreateUserActivityLog(ctx context.Context, p portsiam.UserActivityLogCreateParams) (uint64, error) {
	res, err := r.db.ExecContext(ctx, `
INSERT INTO user_activity_log (
  user_id, action, resource_type, resource_id, details, ip_address, user_agent, session_id
) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
`,
		sql.NullInt64{Int64: int64(p.UserID), Valid: p.UserID != 0},
		strings.TrimSpace(p.Action),
		strings.TrimSpace(p.ResourceType),
		sql.NullInt64{Int64: int64(p.ResourceID), Valid: p.ResourceID != 0},
		sql.NullString{String: strings.TrimSpace(p.DetailsJSON), Valid: strings.TrimSpace(p.DetailsJSON) != ""},
		sql.NullString{String: strings.TrimSpace(p.IPAddress), Valid: strings.TrimSpace(p.IPAddress) != ""},
		sql.NullString{String: strings.TrimSpace(p.UserAgent), Valid: strings.TrimSpace(p.UserAgent) != ""},
		sql.NullString{String: strings.TrimSpace(p.SessionID), Valid: strings.TrimSpace(p.SessionID) != ""},
	)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return uint64(id), nil
}

const activityLogSelect = `
SELECT id, user_id, action, resource_type, resource_id, details, ip_address, user_agent, session_id, created_at
FROM user_activity_log
WHERE (? = 0 OR user_id = ?)
  AND (? = '' OR action = ?)
`

const activityLogOrder = " ORDER BY created_at DESC, id DESC"

func (r *Repository) ListUserActivityLogs(ctx context.Context, filter portsiam.UserActivityLogListFilter, p portscommon.Pagination) ([]portsiam.UserActivityLog, uint64, error) {
	p = normalizePagination(p)
	offset, limit := offsetLimit(p)

	action := strings.TrimSpace(filter.Action)

	total, err := r.CountUserActivityLogs(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	items, err := r.queryActivityLogs(ctx, activityLogSelect+activityLogOrder+" LIMIT ? OFFSET ?", filter.UserID, filter.UserID, action, action, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ListUserActivityLogsPage reads a bounded range ordered from newest to oldest.
func (r *Repository) ListUserActivityLogsPage(ctx context.Context, filter portsiam.UserActivityLogListFilter, before *portsiam.UserActivityLogCursor, limit int) ([]portsiam.UserActivityLog, error) {
	action := strings.TrimSpace(filter.Action)
	query := activityLogSelect
	args := []any{filter.UserID, filter.UserID, action, action}
	if before != nil {
		// Keep NULL timestamps in the ordered range so scanning reports them as on the offset path.
		query += " AND (created_at < ? OR (created_at = ? AND id < ?) OR created_at IS NULL)"
		args = append(args, before.CreatedAt, before.CreatedAt, before.LogID)
	}
	return r.queryActivityLogs(ctx, query+activityLogOrder+" LIMIT ?", append(args, limit)...)
}

func (r *Repository) queryActivityLogs(ctx context.Context, query string, args ...any) ([]portsiam.UserActivityLog, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]portsiam.UserActivityLog, 0)
	for rows.Next() {
		var (
			item        portsiam.UserActivityLog
			userID      sql.NullInt64
			resourceID  sql.NullInt64
			detailsJSON sql.NullString
			ipAddress   sql.NullString
			userAgent   sql.NullString
			sessionID   sql.NullString
		)
		if err := rows.Scan(
			&item.ID,
			&userID,
			&item.Action,
			&item.ResourceType,
			&resourceID,
			&detailsJSON,
			&ipAddress,
			&userAgent,
			&sessionID,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}
		if userID.Valid {
			item.UserID = uint64(userID.Int64)
		}
		if resourceID.Valid {
			item.ResourceID = uint64(resourceID.Int64)
		}
		if detailsJSON.Valid {
			item.DetailsJSON = detailsJSON.String
		}
		if ipAddress.Valid {
			item.IPAddress = ipAddress.String
		}
		if userAgent.Valid {
			item.UserAgent = userAgent.String
		}
		if sessionID.Valid {
			item.SessionID = sessionID.String
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return out, nil
}

func (r *Repository) CountUserActivityLogs(ctx context.Context, filter portsiam.UserActivityLogListFilter) (uint64, error) {
	action := strings.TrimSpace(filter.Action)

	query := `
SELECT COUNT(*)
FROM user_activity_log
WHERE (? = 0 OR user_id = ?)
  AND (? = '' OR action = ?)`
	args := []any{filter.UserID, filter.UserID, action, action}
	if !filter.CreatedSince.IsZero() {
		query += " AND created_at >= ?"
		args = append(args, filter.CreatedSince.UTC())
	}
	var totalI64 int64
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&totalI64); err != nil {
		return 0, err
	}

	return uint64(totalI64), nil
}

func normalizePagination(p portscommon.Pagination) portscommon.Pagination {
	p.Page = portscommon.NormalizePage(p.Page)
	p.PerPage = portscommon.NormalizePerPage(p.PerPage)
	return p
}

func offsetLimit(p portscommon.Pagination) (offset int, limit int) {
	p = normalizePagination(p)
	page := p.Page
	if page <= 0 {
		page = 1
	}
	offset = (page - 1) * p.PerPage
	limit = p.PerPage
	return offset, limit
}

var _ portsiam.ActivityLogRepository = (*Repository)(nil)
