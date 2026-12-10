package mysql

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"

	domainlease "github.com/macielcr7/vms-database/internal/domain/entity/lease"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portslease "github.com/macielcr7/vms-database/internal/domain/repository/lease"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("lease_dvr_engine")}
}

func (r *Repository) AcquireOrRenew(ctx context.Context, p portslease.AcquireOrRenewParams) (portslease.AcquireOrRenewOutput, error) {
	var out portslease.AcquireOrRenewOutput
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		if p.ExpectedFencingToken == nil {
			// Take the row lock even on a duplicate key. A provisional
			// generation zero exists only inside the first acquisition.
			if _, err := tx.ExecContext(ctx, `
INSERT INTO dvr_engine_leases (
  dvr_id, owner_engine_id, owner_instance_id, owner_addr, lease_expires_at, fencing_token, last_renewed_at, created_at, updated_at
) VALUES (?, ?, NULLIF(?, ''), ?, UTC_TIMESTAMP(6), 0, UTC_TIMESTAMP(6), UTC_TIMESTAMP(6), UTC_TIMESTAMP(6))
ON DUPLICATE KEY UPDATE dvr_id = dvr_engine_leases.dvr_id
`, p.DvrID, p.EngineID, p.InstanceID, p.OwnerAddr); err != nil {
				return err
			}
		}

		item, err := lockLease(ctx, tx, p.DvrID)
		if errors.Is(err, portscommon.ErrNotFound) && p.ExpectedFencingToken != nil {
			out.Result = portslease.AcquireOrRenewResultFenced
			return nil
		}
		if err != nil {
			return err
		}
		out.Lease = item

		active := item.FencingToken != 0 && item.LeaseExpiresAt.After(item.ObservedAt)
		sameOwner := item.OwnerEngineID == p.EngineID && item.OwnerInstanceID == p.InstanceID
		if p.ExpectedFencingToken != nil && (!active || !sameOwner || item.FencingToken != *p.ExpectedFencingToken) {
			out.Result = portslease.AcquireOrRenewResultFenced
			return nil
		}

		if active {
			// A boot identity makes a retry after a lost acquire response
			// safe. A legacy caller must prove renewal with its token.
			if !sameOwner || (p.InstanceID == "" && p.ExpectedFencingToken == nil) {
				out.Result = portslease.AcquireOrRenewResultOwnedByOther
				return nil
			}
			out.Result = portslease.AcquireOrRenewResultRenewed
		} else {
			if item.FencingToken == math.MaxUint64 {
				return errors.New("DVR lease fencing generation exhausted")
			}
			item.FencingToken++
			item.OwnerEngineID = p.EngineID
			item.OwnerInstanceID = p.InstanceID
			out.Result = portslease.AcquireOrRenewResultAcquired
		}

		item.OwnerAddr = p.OwnerAddr
		item.LeaseExpiresAt = item.ObservedAt.Add(time.Duration(p.TTLSeconds) * time.Second)
		item.LastRenewedAt = item.ObservedAt
		item.UpdatedAt = item.ObservedAt

		if _, err := tx.ExecContext(ctx, `
UPDATE dvr_engine_leases
SET owner_engine_id = ?, owner_instance_id = NULLIF(?, ''), owner_addr = ?,
    lease_expires_at = ?, fencing_token = ?, last_renewed_at = ?, updated_at = ?
WHERE dvr_id = ?
`,
			item.OwnerEngineID,
			item.OwnerInstanceID,
			item.OwnerAddr,
			item.LeaseExpiresAt,
			item.FencingToken,
			item.LastRenewedAt,
			item.UpdatedAt,
			p.DvrID,
		); err != nil {
			return err
		}

		out.Lease = item
		return nil
	})
	if err != nil {
		return portslease.AcquireOrRenewOutput{}, err
	}
	return out, nil
}

func (r *Repository) Release(ctx context.Context, p portslease.ReleaseParams) (portslease.ReleaseOutput, error) {
	var out portslease.ReleaseOutput
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		item, err := lockLease(ctx, tx, p.DvrID)
		if err != nil {
			if errors.Is(err, portscommon.ErrNotFound) {
				out.Result = portslease.ReleaseResultNotFound
				return nil
			}
			return err
		}
		out.Lease = item

		if item.OwnerEngineID != p.EngineID {
			out.Result = portslease.ReleaseResultNotOwner
			return nil
		}
		if item.FencingToken != p.FencingToken || item.OwnerInstanceID != p.InstanceID {
			out.Result = portslease.ReleaseResultFenced
			return nil
		}

		out.Result = portslease.ReleaseResultReleased
		if !item.LeaseExpiresAt.After(item.ObservedAt) {
			return nil
		}

		item.LeaseExpiresAt = item.ObservedAt
		item.UpdatedAt = item.ObservedAt

		if _, err := tx.ExecContext(ctx, `
UPDATE dvr_engine_leases
SET lease_expires_at = ?, updated_at = ?
WHERE dvr_id = ?
`,
			item.LeaseExpiresAt,
			item.UpdatedAt,
			p.DvrID,
		); err != nil {
			return err
		}

		out.Lease = item
		return nil
	})
	if err != nil {
		return portslease.ReleaseOutput{}, err
	}
	return out, nil
}

func (r *Repository) Get(ctx context.Context, dvrID uint64) (domainlease.DvrEngineLease, error) {
	return scanLease(r.db.QueryRowContext(ctx, selectLease, dvrID))
}

func (r *Repository) CountActiveByOwner(ctx context.Context) ([]portslease.OwnerCount, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT owner_engine_id, owner_addr, COUNT(*) AS active_dvr_count
FROM dvr_engine_leases
WHERE lease_expires_at > UTC_TIMESTAMP(6)
GROUP BY owner_engine_id, owner_addr
ORDER BY active_dvr_count DESC, owner_engine_id ASC, owner_addr ASC
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := make([]portslease.OwnerCount, 0)
	for rows.Next() {
		var item portslease.OwnerCount
		if err := rows.Scan(&item.OwnerEngineID, &item.OwnerAddr, &item.ActiveDvrCount); err != nil {
			return nil, err
		}
		counts = append(counts, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return counts, nil
}

const selectLease = `
SELECT
  dvr_id, owner_engine_id, COALESCE(owner_instance_id, ''), owner_addr, lease_expires_at,
  fencing_token, last_renewed_at, created_at, updated_at, UTC_TIMESTAMP(6)
FROM dvr_engine_leases
WHERE dvr_id = ?
`

func lockLease(ctx context.Context, tx *mysqldb.Tx, dvrID uint64) (domainlease.DvrEngineLease, error) {
	item, err := scanLease(tx.QueryRowContext(ctx, selectLease+"FOR UPDATE", dvrID))
	if err != nil {
		return domainlease.DvrEngineLease{}, err
	}
	// MySQL evaluates the clock at statement start. Sample it again after the
	// lock so a wait cannot shorten a grant or revive an expired generation.
	if err := tx.QueryRowContext(ctx, "SELECT UTC_TIMESTAMP(6)").Scan(&item.ObservedAt); err != nil {
		return domainlease.DvrEngineLease{}, err
	}
	return item, nil
}

func scanLease(row mysqldb.RowScanner) (domainlease.DvrEngineLease, error) {
	var item domainlease.DvrEngineLease
	err := row.Scan(
		&item.DvrID,
		&item.OwnerEngineID,
		&item.OwnerInstanceID,
		&item.OwnerAddr,
		&item.LeaseExpiresAt,
		&item.FencingToken,
		&item.LastRenewedAt,
		&item.CreatedAt,
		&item.UpdatedAt,
		&item.ObservedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domainlease.DvrEngineLease{}, portscommon.ErrNotFound
	}
	if err != nil {
		return domainlease.DvrEngineLease{}, err
	}
	return item, nil
}

var _ portslease.DvrEngineLeaseRepository = (*Repository)(nil)
