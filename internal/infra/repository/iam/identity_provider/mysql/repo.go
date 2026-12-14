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
	db      *mysqldb.DB
	secrets SecretCipher
}

func New(db *mysqldb.DB, secrets SecretCipher) *Repository {
	return &Repository{db: db.WithRepository("iam_identity_provider"), secrets: secrets}
}

const providerSelect = `
SELECT id, provider_key, name, provider_type, issuer_url, client_id, client_secret, client_secret_key_id, redirect_url, scopes,
       allow_email_linking, allowed_email_domains, required_claims_json, sync_email, sync_full_name, sync_role,
       department_claim_key, role_claim_key, default_role_id, role_mapping_json, status, metadata_only,
       last_test_at, last_test_success, last_test_message, created_at, updated_at
FROM identity_providers
`

func (r *Repository) GetByProviderKey(ctx context.Context, providerKey string) (domainiam.IdentityProvider, error) {
	return r.getByProviderKey(ctx, r.db, providerKey)
}

func (r *Repository) getByProviderKey(ctx context.Context, db mysqldb.DBTX, providerKey string) (domainiam.IdentityProvider, error) {
	return r.scanIdentityProvider(db.QueryRowContext(ctx, providerSelect+"WHERE provider_key = ?", providerKey), false)
}

func (r *Repository) List(ctx context.Context) ([]domainiam.IdentityProvider, error) {
	rows, err := r.db.QueryContext(ctx, providerSelect+"ORDER BY name ASC, provider_key ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domainiam.IdentityProvider, 0)
	for rows.Next() {
		item, err := r.scanIdentityProvider(rows, true)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *Repository) Upsert(ctx context.Context, p portsiam.IdentityProviderUpsertParams) (domainiam.IdentityProvider, error) {
	var provider domainiam.IdentityProvider
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		var err error
		switch {
		case p.CreateOnly:
			err = r.create(ctx, tx, p)
		case p.UpdateOnly:
			err = r.update(ctx, tx, p)
		default:
			err = registerMetadata(ctx, tx, p)
		}
		if err != nil {
			return err
		}
		provider, err = r.getByProviderKey(ctx, tx, p.ProviderKey)
		if err != nil {
			return err
		}
		if !p.CreateOnly && !p.UpdateOnly && (provider.IssuerURL != p.IssuerURL || provider.Status != domainiam.EntityStatusActive) {
			return portscommon.ErrConflict
		}
		return nil
	})
	if err != nil {
		return domainiam.IdentityProvider{}, err
	}
	return provider, nil
}

func registerMetadata(ctx context.Context, db mysqldb.DBTX, p portsiam.IdentityProviderUpsertParams) error {
	_, err := db.ExecContext(ctx, `
INSERT INTO identity_providers (provider_key, name, provider_type, issuer_url, status, metadata_only, allow_email_linking)
VALUES (?, ?, ?, ?, 'active', TRUE, ?)
ON DUPLICATE KEY UPDATE id = id
`, p.ProviderKey, p.Name, p.Type, nullString(p.IssuerURL), !p.ApplyEmailLinkingPolicy || p.AllowEmailLinking)
	return err
}

func (r *Repository) create(ctx context.Context, tx *mysqldb.Tx, p portsiam.IdentityProviderUpsertParams) error {
	// A duplicate is classified before validating encryption configuration.
	// The insert acquires the unique key, so concurrent creates cannot overwrite it.
	_, err := tx.ExecContext(ctx, `
INSERT INTO identity_providers (
  provider_key, name, provider_type, issuer_url, client_id, redirect_url, scopes, allow_email_linking,
  allowed_email_domains, required_claims_json, sync_email, sync_full_name, sync_role, department_claim_key,
  role_claim_key, default_role_id, role_mapping_json, status
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, p.ProviderKey, p.Name, p.Type, nullString(p.IssuerURL), nullString(p.ClientID),
		nullString(p.RedirectURL), nullString(joinScopes(p.Scopes)), !p.ApplyEmailLinkingPolicy || p.AllowEmailLinking,
		nullString(joinScopes(p.AllowedEmailDomains)), nullString(marshalRequiredClaims(p.RequiredClaims)),
		p.ApplyProfileSyncPolicy && p.SyncEmail, p.ApplyProfileSyncPolicy && p.SyncFullName, !p.ApplyProfileSyncPolicy || p.SyncRole,
		nullString(p.DepartmentClaimKey), nullString(p.RoleClaimKey), nullRoleID(p.DefaultRoleID),
		nullString(marshalRoleMappings(p.RoleMappings)), p.Status)
	if mysqldb.IsDuplicateKeyErr(err) {
		return portscommon.ErrConflict
	}
	if err != nil {
		return err
	}
	return r.writeSecret(ctx, tx, p.ProviderKey, p.ClientSecret)
}

func (r *Repository) update(ctx context.Context, tx *mysqldb.Tx, p portsiam.IdentityProviderUpsertParams) error {
	var id uint64
	var key string
	var issuer sql.NullString
	var metadataOnly bool
	err := tx.QueryRowContext(ctx, `
SELECT id, provider_key, issuer_url, metadata_only
FROM identity_providers
WHERE provider_key = ?
FOR UPDATE
`, p.ProviderKey).Scan(&id, &key, &issuer, &metadataOnly)
	if errors.Is(err, sql.ErrNoRows) {
		return portscommon.ErrNotFound
	}
	if err != nil {
		return err
	}
	if metadataOnly {
		return portscommon.ErrConflict
	}
	if issuer.String != p.IssuerURL {
		// Link creation locks the same provider before writing the external identity.
		var externalIdentityID uint64
		err := tx.QueryRowContext(ctx, `
SELECT id FROM external_identities WHERE identity_provider_id = ? LIMIT 1 FOR UPDATE
`, id).Scan(&externalIdentityID)
		if err == nil {
			return portscommon.ErrConflict
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}

	_, err = tx.ExecContext(ctx, `
UPDATE identity_providers
SET name = ?,
    provider_type = ?,
    issuer_url = ?,
    client_id = COALESCE(?, client_id),
    redirect_url = COALESCE(?, redirect_url),
    scopes = COALESCE(?, scopes),
    allow_email_linking = IF(?, ?, allow_email_linking),
    allowed_email_domains = IF(?, ?, allowed_email_domains),
    required_claims_json = IF(?, ?, required_claims_json),
    sync_email = IF(?, ?, sync_email),
    sync_full_name = IF(?, ?, sync_full_name),
    sync_role = IF(?, ?, sync_role),
    department_claim_key = IF(?, ?, department_claim_key),
    role_claim_key = IF(?, ?, role_claim_key),
    default_role_id = IF(?, ?, default_role_id),
    role_mapping_json = IF(?, ?, role_mapping_json),
    status = ?,
    last_test_at = NULL,
    last_test_success = FALSE,
    last_test_message = NULL,
    updated_at = CURRENT_TIMESTAMP(6)
WHERE id = ?
`, p.Name, p.Type, nullString(p.IssuerURL), nullString(p.ClientID), nullString(p.RedirectURL), nullString(joinScopes(p.Scopes)),
		p.ApplyEmailLinkingPolicy, p.AllowEmailLinking,
		p.ApplyAllowedEmailDomainPolicy, nullString(joinScopes(p.AllowedEmailDomains)),
		p.ApplyRequiredClaimsPolicy, nullString(marshalRequiredClaims(p.RequiredClaims)),
		p.ApplyProfileSyncPolicy, p.SyncEmail,
		p.ApplyProfileSyncPolicy, p.SyncFullName,
		p.ApplyProfileSyncPolicy, p.SyncRole,
		p.ApplyProfileSyncPolicy, nullString(p.DepartmentClaimKey),
		p.ApplyRoleMappingConfig, nullString(p.RoleClaimKey),
		p.ApplyRoleMappingConfig, nullRoleID(p.DefaultRoleID),
		p.ApplyRoleMappingConfig, nullString(marshalRoleMappings(p.RoleMappings)),
		p.Status, id)
	if err != nil {
		return err
	}
	return r.writeSecret(ctx, tx, key, p.ClientSecret)
}

func (r *Repository) writeSecret(ctx context.Context, tx *mysqldb.Tx, providerKey string, secret *string) error {
	if secret == nil || strings.TrimSpace(*secret) == "" {
		return nil
	}
	return r.saveEncryptedSecret(ctx, tx, providerKey, *secret)
}

func (r *Repository) saveEncryptedSecret(ctx context.Context, tx *mysqldb.Tx, providerKey, secret string) error {
	sealed, err := r.secrets.encrypt(providerKey, secret)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
UPDATE identity_providers
SET client_secret = ?, client_secret_key_id = ?, updated_at = updated_at
WHERE provider_key = ?
`, sealed, r.secrets.activeKeyID, providerKey)
	return err
}

func (r *Repository) scanIdentityProvider(scanner interface{ Scan(dest ...any) error }, listing bool) (domainiam.IdentityProvider, error) {
	var (
		item                domainiam.IdentityProvider
		issuerURL           sql.NullString
		clientID            sql.NullString
		clientSecret        sql.NullString
		clientSecretKeyID   sql.NullString
		redirectURL         sql.NullString
		scopes              sql.NullString
		allowedEmailDomains sql.NullString
		requiredClaimsJSON  sql.NullString
		departmentClaimKey  sql.NullString
		roleClaimKey        sql.NullString
		defaultRoleID       sql.Null[uint64]
		roleMappingsJSON    sql.NullString
		lastTestAt          sql.NullTime
		lastTestMessage     sql.NullString
	)

	err := scanner.Scan(
		&item.ID, &item.ProviderKey, &item.Name, &item.Type, &issuerURL, &clientID, &clientSecret, &clientSecretKeyID,
		&redirectURL, &scopes, &item.AllowEmailLinking, &allowedEmailDomains, &requiredClaimsJSON, &item.SyncEmail,
		&item.SyncFullName, &item.SyncRole, &departmentClaimKey, &roleClaimKey, &defaultRoleID, &roleMappingsJSON,
		&item.Status, &item.MetadataOnly, &lastTestAt, &item.LastTestSuccess, &lastTestMessage, &item.CreatedAt, &item.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domainiam.IdentityProvider{}, portscommon.ErrNotFound
	}
	if err != nil {
		return domainiam.IdentityProvider{}, err
	}

	item.ClientSecret, err = r.secrets.decrypt(item.ProviderKey, clientSecret.String, clientSecretKeyID.String)
	if err != nil {
		// A failed credential must disable only this provider. Point reads and
		// transactional updates still fail closed, including preservation on edit.
		if !listing {
			return domainiam.IdentityProvider{}, err
		}
		item.ClientSecret = ""
		item.CredentialUnavailable = true
	}
	item.IssuerURL = issuerURL.String
	item.ClientID = clientID.String
	item.RedirectURL = redirectURL.String
	item.Scopes = splitScopes(scopes.String)
	item.AllowedEmailDomains = splitScopes(allowedEmailDomains.String)
	item.RequiredClaims = unmarshalRequiredClaims(requiredClaimsJSON.String)
	item.DepartmentClaimKey = departmentClaimKey.String
	item.RoleClaimKey = roleClaimKey.String
	item.DefaultRoleID = defaultRoleID.V
	item.RoleMappings = unmarshalRoleMappings(roleMappingsJSON.String)
	if lastTestAt.Valid {
		item.LastTestAt = lastTestAt.Time.UTC()
		item.LastTestMessage = lastTestMessage.String
	}
	item.Normalize()
	return item, nil
}

func nullRoleID(id uint64) sql.Null[uint64] {
	return sql.Null[uint64]{V: id, Valid: id > 0}
}

func nullString(v string) sql.NullString {
	return sql.NullString{String: v, Valid: strings.TrimSpace(v) != ""}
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
