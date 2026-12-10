package mysql

import "testing"

func TestClassifyStatement(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"SELECT * FROM dvrs WHERE id = ?":                    "select_dvrs",
		"INSERT INTO replay_sessions (camera_id) VALUES (?)": "insert_replay_sessions",
		"UPDATE user_sessions SET is_active = FALSE":         "update_user_sessions",
		"DELETE FROM auth_login_lockouts WHERE id = ?":       "delete_auth_login_lockouts",
		"SET NAMES utf8mb4 COLLATE utf8mb4_unicode_ci":       "set",
		"": "unknown",
	}

	for query, want := range cases {
		query := query
		want := want
		t.Run(want, func(t *testing.T) {
			t.Parallel()
			if got := classifyStatement(query); got != want {
				t.Fatalf("classifyStatement(%q)=%q want %q", query, got, want)
			}
		})
	}
}

func TestNormalizeMetricLabel(t *testing.T) {
	t.Parallel()

	if got := normalizeMetricLabel(" media.replay-session ", "unknown"); got != "media_replay_session" {
		t.Fatalf("normalizeMetricLabel()=%q", got)
	}
}
