CREATE TABLE auth_login_lockouts (
  username_or_email_norm VARCHAR(191) NOT NULL,
  ip_address VARCHAR(64) NOT NULL,
  failures_in_window INT UNSIGNED NOT NULL DEFAULT 0,
  lockout_level INT UNSIGNED NOT NULL DEFAULT 0,
  window_started_at DATETIME(6) NOT NULL,
  last_failed_at DATETIME(6) NOT NULL,
  locked_until DATETIME(6) NULL,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (username_or_email_norm, ip_address),
  KEY idx_auth_login_lockouts_locked_until (locked_until),
  KEY idx_auth_login_lockouts_last_failed_at (last_failed_at)
);
