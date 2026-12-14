package iam

import (
	"strconv"
	"strings"
	"time"
)

type IdentityProviderRoleMapping struct {
	ClaimValue string
	RoleID     uint64
}

type IdentityProviderRequiredClaim struct {
	ClaimKey      string
	AllowedValues []string
}

type IdentityProvider struct {
	ID                    uint64
	ProviderKey           string
	Name                  string
	Type                  string
	IssuerURL             string
	ClientID              string
	ClientSecret          string
	RedirectURL           string
	Scopes                []string
	AllowEmailLinking     bool
	AllowedEmailDomains   []string
	RequiredClaims        []IdentityProviderRequiredClaim
	SyncEmail             bool
	SyncFullName          bool
	SyncRole              bool
	DepartmentClaimKey    string
	RoleClaimKey          string
	DefaultRoleID         uint64
	RoleMappings          []IdentityProviderRoleMapping
	Status                EntityStatus
	MetadataOnly          bool
	LastTestAt            time.Time
	LastTestSuccess       bool
	LastTestMessage       string
	CredentialUnavailable bool
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

func (p *IdentityProvider) Normalize() {
	p.ProviderKey = strings.TrimSpace(p.ProviderKey)
	p.Name = strings.TrimSpace(p.Name)
	p.Type = strings.ToLower(strings.TrimSpace(p.Type))
	p.IssuerURL = strings.TrimSpace(p.IssuerURL)
	p.ClientID = strings.TrimSpace(p.ClientID)
	p.ClientSecret = strings.TrimSpace(p.ClientSecret)
	p.RedirectURL = strings.TrimSpace(p.RedirectURL)
	p.Scopes = normalizeIdentityProviderScopes(p.Scopes)
	p.AllowedEmailDomains = normalizeIdentityProviderDomains(p.AllowedEmailDomains)
	p.RequiredClaims = normalizeIdentityProviderRequiredClaims(p.RequiredClaims)
	p.DepartmentClaimKey = strings.TrimSpace(p.DepartmentClaimKey)
	p.RoleClaimKey = strings.TrimSpace(p.RoleClaimKey)
	p.RoleMappings = normalizeIdentityProviderRoleMappings(p.RoleMappings)
	p.Status = EntityStatus(strings.ToLower(strings.TrimSpace(string(p.Status))))

	if p.Type == "" {
		p.Type = "oidc"
	}
	if p.Status == "" {
		p.Status = EntityStatusActive
	}
}

func normalizeIdentityProviderScopes(scopes []string) []string {
	if len(scopes) == 0 {
		return nil
	}
	out := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		scope = strings.TrimSpace(scope)
		if scope == "" {
			continue
		}
		out = append(out, scope)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeIdentityProviderDomains(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		item = strings.ToLower(strings.TrimSpace(item))
		item = strings.TrimPrefix(item, "@")
		if item == "" {
			continue
		}
		if _, exists := seen[item]; exists {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeIdentityProviderRequiredClaims(items []IdentityProviderRequiredClaim) []IdentityProviderRequiredClaim {
	if len(items) == 0 {
		return nil
	}
	out := make([]IdentityProviderRequiredClaim, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		item.ClaimKey = strings.TrimSpace(item.ClaimKey)
		item.AllowedValues = normalizeIdentityProviderRequiredClaimValues(item.AllowedValues)
		if item.ClaimKey == "" || len(item.AllowedValues) == 0 {
			continue
		}
		key := strings.ToLower(item.ClaimKey) + "|" + strings.ToLower(strings.Join(item.AllowedValues, "|"))
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeIdentityProviderRequiredClaimValues(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		key := strings.ToLower(item)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeIdentityProviderRoleMappings(items []IdentityProviderRoleMapping) []IdentityProviderRoleMapping {
	if len(items) == 0 {
		return nil
	}
	out := make([]IdentityProviderRoleMapping, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		item.ClaimValue = strings.TrimSpace(item.ClaimValue)
		if item.ClaimValue == "" || item.RoleID == 0 {
			continue
		}
		key := strings.ToLower(item.ClaimValue) + "|" + strconv.FormatUint(item.RoleID, 10)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
