package mysql

import (
	"context"
	"database/sql"
	"fmt"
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

func (r *Repository) ListUserActivityLogs(ctx context.Context, filter portsiam.UserActivityLogListFilter, p portscommon.Pagination) ([]portsiam.UserActivityLog, uint64, error) {
	p = normalizePagination(p)
	offset, limit := offsetLimit(p)

	action := strings.TrimSpace(filter.Action)

	total, err := r.CountUserActivityLogs(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT id, user_id, action, resource_type, resource_id, details, ip_address, user_agent, session_id, created_at
FROM user_activity_log
WHERE (? = 0 OR user_id = ?)
  AND (? = '' OR action = ?)
ORDER BY %s
LIMIT ? OFFSET ?
`, "created_at DESC, id DESC"), filter.UserID, filter.UserID, action, action, limit, offset)
	if err != nil {
		return nil, 0, err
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
			return nil, 0, err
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
		return nil, 0, err
	}

	return out, total, nil
}

func (r *Repository) CountUserActivityLogs(ctx context.Context, filter portsiam.UserActivityLogListFilter) (uint64, error) {
	action := strings.TrimSpace(filter.Action)

	var totalI64 int64
	if err := r.db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM user_activity_log
WHERE (? = 0 OR user_id = ?)
  AND (? = '' OR action = ?)
`, filter.UserID, filter.UserID, action, action).Scan(&totalI64); err != nil {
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
