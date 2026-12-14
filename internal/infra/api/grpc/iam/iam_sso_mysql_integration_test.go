//go:build integration

package iam

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
	externalidentity "github.com/macielcr7/vms-database/internal/infra/repository/iam/external_identity/mysql"
	identityprovider "github.com/macielcr7/vms-database/internal/infra/repository/iam/identity_provider/mysql"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestSSOProviderCommandsAgainstMySQL(t *testing.T) {
	ctx, db, prefix := ssoMySQLFixture(t)
	secrets := ssoTestKeyConfig(t)
	repo := identityprovider.New(db, secrets)
	h := NewIamHandler(nil, nil, repo, externalidentity.New(db), nil, nil, nil, nil)
	withoutKeys := NewIamHandler(nil, nil, identityprovider.New(db, identityprovider.SecretCipher{}), nil, nil, nil, nil, nil)

	create := ssoCreateProvider(prefix + "-setup")
	_, err := withoutKeys.UpsertIdentityProvider(ctx, create)
	assertSSOStatus(t, codes.Unavailable, err)
	_, err = h.GetIdentityProviderByProviderKey(ctx, &iampb.GetIdentityProviderByProviderKeyRequest{ProviderKey: create.ProviderKey})
	assertSSOStatus(t, codes.NotFound, err)

	// The race must result in one successful create and conflicts for the other writers.
	const writers = 8
	start := make(chan struct{})
	results := make(chan error, writers)
	for range writers {
		go func() {
			<-start
			_, err := h.UpsertIdentityProvider(ctx, create)
			results <- err
		}()
	}
	close(start)
	successful := 0
	for range writers {
		if err := <-results; err == nil {
			successful++
		} else {
			assertSSOStatus(t, codes.AlreadyExists, err)
		}
	}
	if successful != 1 {
		t.Fatalf("created %d providers, want 1", successful)
	}

	lookup := &iampb.GetIdentityProviderByProviderKeyRequest{ProviderKey: create.ProviderKey}
	provider, err := h.GetIdentityProviderByProviderKey(ctx, lookup)
	assertSSOStatus(t, codes.OK, err)
	initial := provider.GetIdentityProvider()
	if initial.GetMetadataOnly() || initial.GetClientSecret() != create.GetClientSecret() {
		t.Fatal("admin provider was not read with its credential")
	}
	var persisted, keyID string
	if err := db.QueryRowContext(ctx, `SELECT client_secret, client_secret_key_id FROM identity_providers WHERE provider_key = ?`, create.ProviderKey).Scan(&persisted, &keyID); err != nil {
		t.Fatal(err)
	}
	if persisted == create.GetClientSecret() || keyID != "test" {
		t.Fatal("client secret was not encrypted at rest")
	}
	_, err = withoutKeys.GetIdentityProviderByProviderKey(ctx, lookup)
	assertSSOStatus(t, codes.Unavailable, err)

	// The admin can still identify a broken provider even if its key was lost.
	listed, err := withoutKeys.ListIdentityProviders(ctx, &iampb.ListIdentityProvidersRequest{})
	assertSSOStatus(t, codes.OK, err)
	found := false
	for _, it := range listed.GetItems() {
		if it.GetProviderKey() == create.ProviderKey {
			found = true
			if it.GetClientSecret() != "" || !it.GetCredentialUnavailable() || it.GetName() != create.Name {
				t.Fatal("credential failure exposed a secret or hid the provider")
			}
		}
	}
	if !found {
		t.Fatal("inaccessible provider missing in administration")
	}
	connectionTest := &iampb.RecordIdentityProviderConnectionTestRequest{
		ProviderKey: create.ProviderKey,
		TestedAt:    timestamppb.New(initial.GetUpdatedAt().AsTime().Add(time.Microsecond)),
		Success:     true,
		Message:     "discovery passed",
	}
	_, err = h.RecordIdentityProviderConnectionTest(ctx, connectionTest)
	assertSSOStatus(t, codes.OK, err)
	provider, err = h.GetIdentityProviderByProviderKey(ctx, lookup)
	assertSSOStatus(t, codes.OK, err)
	tested := provider.GetIdentityProvider()
	if !tested.GetLastTestSuccess() || tested.GetLastTestMessage() != connectionTest.Message ||
		!tested.GetLastTestAt().AsTime().Equal(connectionTest.TestedAt.AsTime()) ||
		!tested.GetUpdatedAt().AsTime().Equal(initial.GetUpdatedAt().AsTime()) {
		t.Fatal("connection test did not preserve provider configuration and its timestamp")
	}
	connectionTest.TestedAt = initial.GetUpdatedAt()
	_, err = h.RecordIdentityProviderConnectionTest(ctx, connectionTest)
	assertSSOStatus(t, codes.FailedPrecondition, err)

	missing := ssoCreateProvider(prefix + "-missing")
	missing.CreateOnly = false
	missing.UpdateOnly = true
	_, err = h.UpsertIdentityProvider(ctx, missing)
	assertSSOStatus(t, codes.NotFound, err)
	updated, err := h.UpsertIdentityProvider(ctx, &iampb.UpsertIdentityProviderRequest{
		ProviderKey: create.ProviderKey, Name: "renamed", IssuerUrl: create.IssuerUrl,
		Status: iampb.EntityStatus_ENTITY_STATUS_INACTIVE, UpdateOnly: true,
	})
	assertSSOStatus(t, codes.OK, err)
	if updated.GetIdentityProvider().GetClientSecret() != create.GetClientSecret() || updated.GetIdentityProvider().GetLastTestAt() != nil {
		t.Fatal("edit did not preserve secret or reset the previous test")
	}
	_, err = h.RecordIdentityProviderConnectionTest(ctx, connectionTest)
	assertSSOStatus(t, codes.FailedPrecondition, err)
	_, err = h.UpsertIdentityProvider(ctx, &iampb.UpsertIdentityProviderRequest{
		ProviderKey: create.ProviderKey, Name: "runtime", IssuerUrl: create.IssuerUrl,
		Status: iampb.EntityStatus_ENTITY_STATUS_ACTIVE,
	})
	assertSSOStatus(t, codes.FailedPrecondition, err)
	provider, err = h.GetIdentityProviderByProviderKey(ctx, lookup)
	assertSSOStatus(t, codes.OK, err)
	if provider.GetIdentityProvider().GetStatus() != iampb.EntityStatus_ENTITY_STATUS_INACTIVE {
		t.Fatal("runtime registration reactivated the provider")
	}

	discovery := ssoCreateProvider(prefix + "-discovery")
	discovery.CreateOnly = false
	_, err = h.UpsertIdentityProvider(ctx, discovery)
	assertSSOStatus(t, codes.InvalidArgument, err)
	discovery.ClientId = ""
	discovery.ClientSecret = nil
	discovery.RedirectUrl = ""
	first, err := h.UpsertIdentityProvider(ctx, discovery)
	assertSSOStatus(t, codes.OK, err)
	if !first.GetIdentityProvider().GetMetadataOnly() || first.GetIdentityProvider().GetClientSecret() != "" || first.GetIdentityProvider().GetClientId() != "" {
		t.Fatal("runtime registration must write only discovery metadata")
	}
	discovery.Name = "must not replace existing name"
	second, err := h.UpsertIdentityProvider(ctx, discovery)
	assertSSOStatus(t, codes.OK, err)
	if second.GetIdentityProvider().GetId() != first.GetIdentityProvider().GetId() || second.GetIdentityProvider().GetName() != first.GetIdentityProvider().GetName() {
		t.Fatal("repeat discovery registration altered the saved provider")
	}
	discovery.UpdateOnly = true
	_, err = h.UpsertIdentityProvider(ctx, discovery)
	assertSSOStatus(t, codes.FailedPrecondition, err)
	discovery.UpdateOnly = false
	discovery.CreateOnly = true
	_, err = h.UpsertIdentityProvider(ctx, discovery)
	assertSSOStatus(t, codes.AlreadyExists, err)
}

func TestSSOExternalIdentityCommandsAgainstMySQL(t *testing.T) {
	ctx, db, prefix := ssoMySQLFixture(t)
	secrets := ssoTestKeyConfig(t)
	h := NewIamHandler(nil, nil, identityprovider.New(db, secrets), externalidentity.New(db), nil, nil, nil, nil)
	create := ssoCreateProvider(prefix + "-a")
	first, err := h.UpsertIdentityProvider(ctx, create)
	assertSSOStatus(t, codes.OK, err)
	second, err := h.UpsertIdentityProvider(ctx, ssoCreateProvider(prefix+"-b"))
	assertSSOStatus(t, codes.OK, err)
	firstID := first.GetIdentityProvider().GetId()
	secondID := second.GetIdentityProvider().GetId()
	userA := ssoFixtureUser(t, ctx, db, prefix+"-a", true, "active")
	userB := ssoFixtureUser(t, ctx, db, prefix+"-b", false, "active")
	userC := ssoFixtureUser(t, ctx, db, prefix+"-c", true, "active")
	inactive := ssoFixtureUser(t, ctx, db, prefix+"-inactive", true, "inactive")

	link := &iampb.UpsertExternalIdentityRequest{
		IdentityProviderId: firstID, UserId: userA, ExternalSubject: "Subject", CreateOnly: true,
		ExpectedIssuer: create.IssuerUrl, LastLoginAt: timestamppb.Now(),
	}
	linked, err := h.UpsertExternalIdentity(ctx, link)
	assertSSOStatus(t, codes.OK, err)
	if linked.GetExternalIdentity().GetLastLoginAt() != nil {
		t.Fatal("manual association recorded a login")
	}
	_, err = h.UpsertExternalIdentity(ctx, link)
	assertSSOStatus(t, codes.FailedPrecondition, err)

	link.CreateOnly = false
	loggedIn, err := h.UpsertExternalIdentity(ctx, link)
	assertSSOStatus(t, codes.OK, err)
	if loggedIn.GetExternalIdentity().GetId() != linked.GetExternalIdentity().GetId() || loggedIn.GetExternalIdentity().GetLastLoginAt() == nil {
		t.Fatal("login did not update the same association")
	}
	link.UserId = userB
	_, err = h.UpsertExternalIdentity(ctx, link)
	assertSSOStatus(t, codes.FailedPrecondition, err)
	link.ExternalSubject = "subject"
	_, err = h.UpsertExternalIdentity(ctx, link)
	assertSSOStatus(t, codes.OK, err)
	link.ExternalSubject = "other subject for same user"
	_, err = h.UpsertExternalIdentity(ctx, link)
	assertSSOStatus(t, codes.FailedPrecondition, err)
	link.UserId = userC
	link.ExternalSubject = "Subject "
	_, err = h.UpsertExternalIdentity(ctx, link)
	assertSSOStatus(t, codes.OK, err)

	for subject, userID := range map[string]uint64{"Subject": userA, "subject": userB, "Subject ": userC} {
		found, err := h.GetExternalIdentityByProviderSubject(ctx, &iampb.GetExternalIdentityByProviderSubjectRequest{
			IdentityProviderId: firstID, ExternalSubject: subject,
		})
		assertSSOStatus(t, codes.OK, err)
		if got := found.GetExternalIdentity(); got.GetUserId() != userID || got.GetExternalSubject() != subject {
			t.Fatalf("lookup for %q returned a different subject or user", subject)
		}
	}
	_, err = h.GetExternalIdentityByProviderSubject(ctx, &iampb.GetExternalIdentityByProviderSubjectRequest{
		IdentityProviderId: firstID, ExternalSubject: "SUBJECT",
	})
	assertSSOStatus(t, codes.NotFound, err)

	link.IdentityProviderId = secondID
	link.UserId = inactive
	_, err = h.UpsertExternalIdentity(ctx, link)
	assertSSOStatus(t, codes.FailedPrecondition, err)
	link.UserId = userA
	link.ExpectedIssuer = "https://stale-issuer.example/"
	_, err = h.UpsertExternalIdentity(ctx, link)
	assertSSOStatus(t, codes.FailedPrecondition, err)
	link.ExpectedIssuer = second.GetIdentityProvider().GetIssuerUrl()
	link.ExternalSubject = strings.Repeat("s", 255)
	_, err = h.UpsertExternalIdentity(ctx, link)
	assertSSOStatus(t, codes.OK, err)
	link.ExternalSubject += "s"
	_, err = h.UpsertExternalIdentity(ctx, link)
	assertSSOStatus(t, codes.InvalidArgument, err)

	list := &iampb.ListExternalIdentitiesRequest{Pagination: &iampb.PaginationRequest{PerPage: 1, Page: 5, Query: strings.ToUpper(prefix)}}
	for _, want := range []struct {
		providerID    uint64
		delegatedOnly bool
		total, unique uint64
	}{
		{0, false, 4, 3}, {0, true, 3, 2}, {firstID, false, 3, 3}, {firstID, true, 2, 2},
	} {
		list.IdentityProviderId = want.providerID
		list.DelegatedAssignableOnly = want.delegatedOnly
		found, err := h.ListExternalIdentities(ctx, list)
		assertSSOStatus(t, codes.OK, err)
		if found.GetMeta().GetTotal() != want.total || found.GetUniqueUsers() != want.unique || len(found.GetItems()) != 0 {
			t.Fatalf("page and counts do not match filter: got %d links and %d unique users, want %d and %d",
				found.GetMeta().GetTotal(), found.GetUniqueUsers(), want.total, want.unique)
		}
	}

	create.CreateOnly = false
	create.UpdateOnly = true
	create.IssuerUrl = "https://new-issuer.example/"
	_, err = h.UpsertIdentityProvider(ctx, create)
	assertSSOStatus(t, codes.FailedPrecondition, err)
	lookup := &iampb.GetIdentityProviderByProviderKeyRequest{ProviderKey: create.ProviderKey}
	provider, err := h.GetIdentityProviderByProviderKey(ctx, lookup)
	assertSSOStatus(t, codes.OK, err)
	if provider.GetIdentityProvider().GetIssuerUrl() != first.GetIdentityProvider().GetIssuerUrl() {
		t.Fatal("issuer changed while the provider had linked identities")
	}

	empty := ssoCreateProvider(prefix + "-race")
	created, err := h.UpsertIdentityProvider(ctx, empty)
	assertSSOStatus(t, codes.OK, err)
	start := make(chan struct{})
	linkResult := make(chan error, 1)
	editResult := make(chan error, 1)
	go func() {
		<-start
		_, err := h.UpsertExternalIdentity(ctx, &iampb.UpsertExternalIdentityRequest{
			IdentityProviderId: created.GetIdentityProvider().GetId(), UserId: userA,
			ExternalSubject: "first login", ExpectedIssuer: created.GetIdentityProvider().GetIssuerUrl(),
		})
		linkResult <- err
	}()
	empty.CreateOnly = false
	empty.UpdateOnly = true
	empty.IssuerUrl = "https://new-issuer.example/"
	go func() {
		<-start
		_, err := h.UpsertIdentityProvider(ctx, empty)
		editResult <- err
	}()
	close(start)
	linkErr, editErr := <-linkResult, <-editResult
	if linkErr == nil {
		assertSSOStatus(t, codes.FailedPrecondition, editErr)
	} else {
		assertSSOStatus(t, codes.FailedPrecondition, linkErr)
		assertSSOStatus(t, codes.OK, editErr)
	}
}

func ssoMySQLFixture(t *testing.T) (context.Context, *mysqldb.DB, string) {
	t.Helper()
	dsn := os.Getenv("VMS_SSO_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("requires a migrated disposable MySQL database in VMS_SSO_TEST_MYSQL_DSN")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	db, err := mysqldb.OpenContext(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	prefix := fmt.Sprintf("ssotest-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		pattern := prefix + "-%"
		for _, stmt := range []string{
			"DELETE FROM identity_providers WHERE provider_key LIKE ?",
			"DELETE FROM users WHERE username LIKE ?",
			"DELETE FROM roles WHERE name LIKE ?",
		} {
			if _, err := db.ExecContext(cleanupCtx, stmt, pattern); err != nil {
				t.Errorf("cleanup SSO integration fixtures: %v", err)
			}
		}
	})
	return ctx, db, prefix
}

func ssoFixtureUser(t *testing.T, ctx context.Context, db *mysqldb.DB, name string, delegated bool, userStatus string) uint64 {
	t.Helper()
	role, err := db.ExecContext(ctx, `INSERT INTO roles (name, delegated_assignable) VALUES (?, ?)`, name, delegated)
	if err != nil {
		t.Fatal(err)
	}
	roleID, err := role.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	user, err := db.ExecContext(ctx, `INSERT INTO users (username, email, password_hash, full_name, role_id, status) VALUES (?, ?, 'fixture', ?, ?, ?)`,
		name, name+"@example.com", name, roleID, userStatus)
	if err != nil {
		t.Fatal(err)
	}
	userID, err := user.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return uint64(userID)
}

func ssoTestKeyConfig(t *testing.T) identityprovider.SecretCipher {
	t.Helper()
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		t.Fatal(err)
	}
	secrets, err := identityprovider.NewSecretCipher("test", fmt.Sprintf(`{"test":%q}`, base64.StdEncoding.EncodeToString(key[:])))
	if err != nil {
		t.Fatal(err)
	}
	return secrets
}

func ssoCreateProvider(key string) *iampb.UpsertIdentityProviderRequest {
	secret := "fixture client credential"
	return &iampb.UpsertIdentityProviderRequest{
		ProviderKey: key, Name: key, CreateOnly: true, Status: iampb.EntityStatus_ENTITY_STATUS_ACTIVE,
		IssuerUrl: "https://issuer.example/", ClientId: "fixture", ClientSecret: &secret,
		RedirectUrl: "https://admin.example/v1/auth/sso/" + key + "/callback",
	}
}

func assertSSOStatus(t *testing.T, want codes.Code, err error) {
	t.Helper()
	if code := status.Code(err); code != want {
		t.Fatalf("gRPC returned %v, want %v: %v", code, want, err)
	}
}
