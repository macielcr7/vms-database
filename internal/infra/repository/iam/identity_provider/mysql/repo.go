package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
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
	return &Repository{db: db.WithRepository("iam_identity_provider")}
}

func (r *Repository) GetByProviderKey(ctx context.Context, providerKey string) (domainiam.IdentityProvider, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, provider_key, name, provider_type, issuer_url, client_id, client_secret, redirect_url, scopes, allow_email_linking, allowed_email_domains, required_claims_json, sync_email, sync_full_name, sync_role, department_claim_key, role_claim_key, default_role_id, role_mapping_json, status, created_at, updated_at
FROM identity_providers
WHERE provider_key = ?
`, strings.TrimSpace(providerKey))
	return scanIdentityProvider(row)
}

func (r *Repository) List(ctx context.Context) ([]domainiam.IdentityProvider, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT id, provider_key, name, provider_type, issuer_url, client_id, client_secret, redirect_url, scopes, allow_email_linking, allowed_email_domains, required_claims_json, sync_email, sync_full_name, sync_role, department_claim_key, role_claim_key, default_role_id, role_mapping_json, status, created_at, updated_at
FROM identity_providers
ORDER BY name ASC, provider_key ASC
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domainiam.IdentityProvider, 0)
	for rows.Next() {
		item, err := scanIdentityProvider(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repository) Upsert(ctx context.Context, p portsiam.IdentityProviderUpsertParams) (domainiam.IdentityProvider, error) {
	var clientSecret any
	if p.ClientSecret != nil {
		clientSecret = nullString(strings.TrimSpace(*p.ClientSecret))
	} else {
		clientSecret = nil
	}
	allowEmailLinking := true
	if p.ApplyEmailLinkingPolicy {
		allowEmailLinking = p.AllowEmailLinking
	}
	var allowedEmailDomains any
	if p.ApplyAllowedEmailDomainPolicy {
		allowedEmailDomains = nullString(joinScopes(p.AllowedEmailDomains))
	} else {
		allowedEmailDomains = sql.NullString{}
	}
	var requiredClaimsJSON any
	if p.ApplyRequiredClaimsPolicy {
		requiredClaimsJSON = nullString(marshalRequiredClaims(p.RequiredClaims))
	} else {
		requiredClaimsJSON = sql.NullString{}
	}
	syncEmail := false
	syncFullName := false
	syncRole := true
	departmentClaimKey := sql.NullString{}
	if p.ApplyProfileSyncPolicy {
		syncEmail = p.SyncEmail
		syncFullName = p.SyncFullName
		syncRole = p.SyncRole
		departmentClaimKey = nullString(strings.TrimSpace(p.DepartmentClaimKey))
	}
	var roleClaimKey any
	var defaultRoleID any
	var roleMappingsJSON any
	if p.ApplyRoleMappingConfig {
		roleClaimKey = nullString(strings.TrimSpace(p.RoleClaimKey))
		if p.DefaultRoleID > 0 {
			defaultRoleID = sql.NullInt64{Int64: int64(p.DefaultRoleID), Valid: true}
		} else {
			defaultRoleID = sql.NullInt64{}
		}
		roleMappingsJSON = nullString(marshalRoleMappings(p.RoleMappings))
	} else {
		roleClaimKey = sql.NullString{}
		defaultRoleID = sql.NullInt64{}
		roleMappingsJSON = sql.NullString{}
	}

	res, err := r.db.ExecContext(ctx, `
INSERT INTO identity_providers (
  provider_key, name, provider_type, issuer_url, client_id, client_secret, redirect_url, scopes, allow_email_linking, allowed_email_domains, required_claims_json, sync_email, sync_full_name, sync_role, department_claim_key, role_claim_key, default_role_id, role_mapping_json, status
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
  name = VALUES(name),
  provider_type = VALUES(provider_type),
  issuer_url = VALUES(issuer_url),
  client_id = COALESCE(VALUES(client_id), client_id),
  client_secret = COALESCE(?, client_secret),
  redirect_url = COALESCE(VALUES(redirect_url), redirect_url),
  scopes = COALESCE(VALUES(scopes), scopes),
  allow_email_linking = CASE WHEN ? THEN VALUES(allow_email_linking) ELSE allow_email_linking END,
  allowed_email_domains = CASE WHEN ? THEN VALUES(allowed_email_domains) ELSE allowed_email_domains END,
  required_claims_json = CASE WHEN ? THEN VALUES(required_claims_json) ELSE required_claims_json END,
  sync_email = CASE WHEN ? THEN VALUES(sync_email) ELSE sync_email END,
  sync_full_name = CASE WHEN ? THEN VALUES(sync_full_name) ELSE sync_full_name END,
  sync_role = CASE WHEN ? THEN VALUES(sync_role) ELSE sync_role END,
  department_claim_key = CASE WHEN ? THEN VALUES(department_claim_key) ELSE department_claim_key END,
  role_claim_key = CASE WHEN ? THEN VALUES(role_claim_key) ELSE role_claim_key END,
  default_role_id = CASE WHEN ? THEN VALUES(default_role_id) ELSE default_role_id END,
  role_mapping_json = CASE WHEN ? THEN VALUES(role_mapping_json) ELSE role_mapping_json END,
  status = VALUES(status),
  updated_at = UTC_TIMESTAMP(),
  id = LAST_INSERT_ID(id)
`,
		strings.TrimSpace(p.ProviderKey),
		strings.TrimSpace(p.Name),
		strings.TrimSpace(p.Type),
		nullString(strings.TrimSpace(p.IssuerURL)),
		nullString(strings.TrimSpace(p.ClientID)),
		clientSecret,
		nullString(strings.TrimSpace(p.RedirectURL)),
		nullString(joinScopes(p.Scopes)),
		allowEmailLinking,
		allowedEmailDomains,
		requiredClaimsJSON,
		syncEmail,
		syncFullName,
		syncRole,
		departmentClaimKey,
		roleClaimKey,
		defaultRoleID,
		roleMappingsJSON,
		strings.TrimSpace(p.Status),
		clientSecret,
		p.ApplyEmailLinkingPolicy,
		p.ApplyAllowedEmailDomainPolicy,
		p.ApplyRequiredClaimsPolicy,
		p.ApplyProfileSyncPolicy,
		p.ApplyProfileSyncPolicy,
		p.ApplyProfileSyncPolicy,
		p.ApplyProfileSyncPolicy,
		p.ApplyRoleMappingConfig,
		p.ApplyRoleMappingConfig,
		p.ApplyRoleMappingConfig,
	)
	if err != nil {
		return domainiam.IdentityProvider{}, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return domainiam.IdentityProvider{}, err
	}
	return r.getByID(ctx, uint64(id))
}

func (r *Repository) getByID(ctx context.Context, identityProviderID uint64) (domainiam.IdentityProvider, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, provider_key, name, provider_type, issuer_url, client_id, client_secret, redirect_url, scopes, allow_email_linking, allowed_email_domains, required_claims_json, sync_email, sync_full_name, sync_role, department_claim_key, role_claim_key, default_role_id, role_mapping_json, status, created_at, updated_at
FROM identity_providers
WHERE id = ?
`, identityProviderID)
	return scanIdentityProvider(row)
}

func scanIdentityProvider(scanner interface{ Scan(dest ...any) error }) (domainiam.IdentityProvider, error) {
	var (
		item                domainiam.IdentityProvider
		issuerURL           sql.NullString
		clientID            sql.NullString
		clientSecret        sql.NullString
		redirectURL         sql.NullString
		scopes              sql.NullString
		allowEmailLinking   bool
		allowedEmailDomains sql.NullString
		requiredClaimsJSON  sql.NullString
		syncEmail           bool
		syncFullName        bool
		syncRole            bool
		departmentClaimKey  sql.NullString
		roleClaimKey        sql.NullString
		defaultRoleID       sql.NullInt64
		roleMappingsJSON    sql.NullString
		statusText          string
		typeText            string
	)

	err := scanner.Scan(
		&item.ID,
		&item.ProviderKey,
		&item.Name,
		&typeText,
		&issuerURL,
		&clientID,
		&clientSecret,
		&redirectURL,
		&scopes,
		&allowEmailLinking,
		&allowedEmailDomains,
		&requiredClaimsJSON,
		&syncEmail,
		&syncFullName,
		&syncRole,
		&departmentClaimKey,
		&roleClaimKey,
		&defaultRoleID,
		&roleMappingsJSON,
		&statusText,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainiam.IdentityProvider{}, portscommon.ErrNotFound
		}
		return domainiam.IdentityProvider{}, err
	}

	item.Type = typeText
	item.IssuerURL = nullStringValue(issuerURL)
	item.ClientID = nullStringValue(clientID)
	item.ClientSecret = nullStringValue(clientSecret)
	item.RedirectURL = nullStringValue(redirectURL)
	item.Scopes = splitScopes(nullStringValue(scopes))
	item.AllowEmailLinking = allowEmailLinking
	item.AllowedEmailDomains = splitScopes(nullStringValue(allowedEmailDomains))
	item.RequiredClaims = unmarshalRequiredClaims(nullStringValue(requiredClaimsJSON))
	item.SyncEmail = syncEmail
	item.SyncFullName = syncFullName
	item.SyncRole = syncRole
	item.DepartmentClaimKey = nullStringValue(departmentClaimKey)
	item.RoleClaimKey = nullStringValue(roleClaimKey)
	if defaultRoleID.Valid && defaultRoleID.Int64 > 0 {
		item.DefaultRoleID = uint64(defaultRoleID.Int64)
	}
	item.RoleMappings = unmarshalRoleMappings(nullStringValue(roleMappingsJSON))
	item.Status = domainiam.EntityStatus(statusText)
	item.Normalize()
	return item, nil
}

func nullString(v string) sql.NullString {
	return sql.NullString{String: v, Valid: strings.TrimSpace(v) != ""}
}

func nullStringValue(v sql.NullString) string {
	if !v.Valid {
		return ""
	}
	return v.String
}

func joinScopes(scopes []string) string {
	if len(scopes) == 0 {
		return ""
	}
	return strings.Join(scopes, ",")
}

func splitScopes(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		out = append(out, part)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func marshalRoleMappings(items []domainiam.IdentityProviderRoleMapping) string {
	if len(items) == 0 {
		return ""
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return ""
	}
	return string(raw)
}

func unmarshalRoleMappings(raw string) []domainiam.IdentityProviderRoleMapping {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var items []domainiam.IdentityProviderRoleMapping
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil
	}
	return items
}

func marshalRequiredClaims(items []domainiam.IdentityProviderRequiredClaim) string {
	if len(items) == 0 {
		return ""
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return ""
	}
	return string(raw)
}

func unmarshalRequiredClaims(raw string) []domainiam.IdentityProviderRequiredClaim {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var items []domainiam.IdentityProviderRequiredClaim
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil
	}
	return items
}
