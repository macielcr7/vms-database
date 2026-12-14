//go:build integration

package iam

import (
	"testing"

	externalidentity "github.com/macielcr7/vms-database/internal/infra/repository/iam/external_identity/mysql"
	identityprovider "github.com/macielcr7/vms-database/internal/infra/repository/iam/identity_provider/mysql"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	"google.golang.org/grpc/codes"
)

func TestSSOBindingConditionalWritesAgainstMySQL(t *testing.T) {
	ctx, db, prefix := ssoMySQLFixture(t)
	h := NewIamHandler(nil, nil, identityprovider.New(db, ssoTestKeyConfig(t)), externalidentity.New(db), nil, nil, nil, nil)
	provider, err := h.UpsertIdentityProvider(ctx, ssoCreateProvider(prefix+"-provider"))
	assertSSOStatus(t, codes.OK, err)
	owner := ssoFixtureUser(t, ctx, db, prefix+"-owner", true, "active")
	newOwner := ssoFixtureUser(t, ctx, db, prefix+"-new-owner", false, "active")
	other := ssoFixtureUser(t, ctx, db, prefix+"-other", true, "active")
	link := &iampb.UpsertExternalIdentityRequest{
		CreateOnly:         true,
		IdentityProviderId: provider.GetIdentityProvider().GetId(),
		ExpectedIssuer:     provider.GetIdentityProvider().GetIssuerUrl(),
		UserId:             owner,
		ExternalSubject:    "verified-subject",
	}
	bound, err := h.UpsertExternalIdentity(ctx, link)
	assertSSOStatus(t, codes.OK, err)
	bindingID := bound.GetExternalIdentity().GetId()
	login := &iampb.UpsertExternalIdentityRequest{
		ExpectedExternalIdentityId: bindingID,
		IdentityProviderId:         link.IdentityProviderId,
		ExpectedIssuer:             link.ExpectedIssuer,
		UserId:                     owner,
		ExternalSubject:            link.ExternalSubject,
	}
	loggedIn, err := h.UpsertExternalIdentity(ctx, login)
	assertSSOStatus(t, codes.OK, err)
	if loggedIn.GetExternalIdentity().GetLastLoginAt() == nil {
		t.Fatal("conditional login did not update the existing binding")
	}

	_, err = h.RebindExternalIdentity(ctx, &iampb.RebindExternalIdentityRequest{
		ExternalIdentityId: bindingID, UserId: newOwner, ExpectedUserId: owner,
	})
	assertSSOStatus(t, codes.OK, err)
	_, err = h.RebindExternalIdentity(ctx, &iampb.RebindExternalIdentityRequest{
		ExternalIdentityId: bindingID, UserId: other, ExpectedUserId: owner,
	})
	assertSSOStatus(t, codes.AlreadyExists, err)
	_, err = h.DeleteExternalIdentity(ctx, &iampb.DeleteExternalIdentityRequest{
		ExternalIdentityId: bindingID, ExpectedUserId: owner,
	})
	assertSSOStatus(t, codes.FailedPrecondition, err)
	_, err = h.UpsertExternalIdentity(ctx, login)
	assertSSOStatus(t, codes.FailedPrecondition, err)

	_, err = h.DeleteExternalIdentity(ctx, &iampb.DeleteExternalIdentityRequest{
		ExternalIdentityId: bindingID, ExpectedUserId: newOwner,
	})
	assertSSOStatus(t, codes.OK, err)
	login.UserId = newOwner
	_, err = h.UpsertExternalIdentity(ctx, login)
	assertSSOStatus(t, codes.FailedPrecondition, err)
	lookup := &iampb.GetExternalIdentityByProviderSubjectRequest{
		IdentityProviderId: link.IdentityProviderId, ExternalSubject: link.ExternalSubject,
	}
	_, err = h.GetExternalIdentityByProviderSubject(ctx, lookup)
	assertSSOStatus(t, codes.NotFound, err)

	link.UserId = newOwner
	replacement, err := h.UpsertExternalIdentity(ctx, link)
	assertSSOStatus(t, codes.OK, err)
	_, err = h.UpsertExternalIdentity(ctx, login)
	assertSSOStatus(t, codes.FailedPrecondition, err)
	current, err := h.GetExternalIdentityByProviderSubject(ctx, lookup)
	assertSSOStatus(t, codes.OK, err)
	if item := current.GetExternalIdentity(); item.GetId() == bindingID || item.GetId() != replacement.GetExternalIdentity().GetId() || item.GetLastLoginAt() != nil {
		t.Fatal("stale login touched the manually restored binding")
	}
}
