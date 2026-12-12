package mysql

import (
	"context"
	"database/sql"

	"github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

// ListActiveHealthPage reads only the fields used by the snapshot job.
func (r *Repository) ListActiveHealthPage(ctx context.Context, page portscatalog.HealthPage) ([]catalog.Dvr, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT id, name, manufacturer, model, firmware_version, serial_number, status
FROM dvrs
WHERE status = 'active' AND id > ?
  AND (? = 0 OR condominium_id IS NULL OR condominium_id = 0 OR condominium_id = ?)
ORDER BY id ASC LIMIT ?`, page.AfterID, page.CondominiumID, page.CondominiumID, page.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]catalog.Dvr, 0, page.Limit)
	for rows.Next() {
		var d catalog.Dvr
		var model, firmware, serial, status sql.NullString
		if err := rows.Scan(&d.ID, &d.Name, &d.Manufacturer, &model, &firmware, &serial, &status); err != nil {
			return nil, err
		}
		d.Model, d.FirmwareVersion, d.SerialNumber, d.Status = model.String, firmware.String, serial.String, status.String
		d.Normalize()
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

var _ portscatalog.DvrHealthPageRepository = (*Repository)(nil)
