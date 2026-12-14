//go:build integration

package smoke_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
)

func TestSmoke_VmsDatabaseActivityLogCursor(t *testing.T) {
	db, conn := rpcLimitsFixture(t)
	auth := authpb.NewVmsDatabaseAuthServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	name := "activity_cursor_" + randomHex(t, 6)
	roleID := insertRPCFixture(t, db, "INSERT INTO roles (name) VALUES (?)", name)
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(), "DELETE FROM roles WHERE id = ?", roleID); err != nil {
			t.Error(err)
		}
	})
	userID := insertRPCFixture(t, db, `
INSERT INTO users (username, email, password_hash, full_name, role_id) VALUES (?, ?, 'synthetic', 'Audit fixture', ?)
`, name, name+"@example.test", roleID)
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(), "DELETE FROM users WHERE id = ?", userID); err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(), "DELETE FROM user_activity_log WHERE resource_type = ?", name); err != nil {
			t.Error(err)
		}
	})
	addLog := func(user uint64, action string, at time.Time) {
		t.Helper()
		_, err := db.ExecContext(ctx, `
INSERT INTO user_activity_log (user_id, action, resource_type, details, created_at)
VALUES (NULLIF(?, 0), ?, ?, '{"fixture":true}', ?)
`, user, action, name, at)
		if err != nil {
			t.Fatal(err)
		}
	}
	const matching = 235
	latest := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	for i := range matching {
		at := latest
		if i%3 == 0 {
			at = at.Add(-time.Second)
		}
		addLog(userID, name, at)
	}
	addLog(0, name, latest)
	addLog(userID, name+"_other", latest)

	var baseline []*authpb.UserActivityLog
	for page := uint32(1); len(baseline) < matching; page++ {
		legacy, err := auth.ListUserActivityLogs(ctx, &authpb.ListUserActivityLogsRequest{UserId: userID, Action: name, Page: page, PerPage: 500})
		if err != nil || legacy.GetTotal() != matching || len(legacy.GetItems()) == 0 {
			t.Fatalf("offset page %d: total=%d, items=%d, err=%v", page, legacy.GetTotal(), len(legacy.GetItems()), err)
		}
		baseline = append(baseline, legacy.GetItems()...)
	}
	explicit, err := auth.CountUserActivityLogs(ctx, &authpb.CountUserActivityLogsRequest{UserId: userID, Action: name})
	if err != nil || explicit.GetTotal() != matching {
		t.Fatalf("explicit count: total=%d, err=%v", explicit.GetTotal(), err)
	}
	_, err = auth.ListUserActivityLogsPage(ctx, &authpb.ListUserActivityLogsPageRequest{Before: &authpb.UserActivityLogCursor{LogId: 1}})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("cursor without timestamp: %v", err)
	}

	var cursor *authpb.UserActivityLogCursor
	var items []*authpb.UserActivityLog
	for page := range 3 {
		resp, err := auth.ListUserActivityLogsPage(ctx, &authpb.ListUserActivityLogsPageRequest{
			UserId: userID, Action: " " + name + " ", Before: cursor,
		})
		if err != nil {
			t.Fatalf("cursor page %d: %v", page+1, err)
		}
		items = append(items, resp.GetItems()...)
		cursor = resp.GetNext()
		if page < 2 && (len(resp.GetItems()) != 100 || cursor == nil) {
			t.Fatalf("cursor page %d: items=%d, next=%v", page+1, len(resp.GetItems()), cursor)
		}
		if page == 0 {
			// A fresh entry tied with the cursor timestamp sorts ahead of that cursor.
			addLog(userID, name, cursor.GetCreatedAt().AsTime())
		}
	}
	if cursor != nil || len(items) != len(baseline) {
		t.Fatalf("cursor export returned %d logs, want %d, next=%v", len(items), len(baseline), cursor)
	}
	for i, item := range items {
		if !proto.Equal(baseline[i], item) {
			t.Fatalf("mismatched log at position %d: id=%d, want %d", i, item.GetId(), baseline[i].GetId())
		}
	}
}
