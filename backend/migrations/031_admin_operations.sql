ALTER TABLE users ADD COLUMN token_version INT NOT NULL DEFAULT 0;
ALTER TABLE generations ADD COLUMN retry_count INT NOT NULL DEFAULT 0;
ALTER TABLE generations ADD COLUMN last_retry_at DATETIME NULL;
ALTER TABLE admin_sessions ADD COLUMN ip_address VARCHAR(64) NULL;
ALTER TABLE admin_sessions ADD COLUMN user_agent VARCHAR(500) NULL;
CREATE TABLE IF NOT EXISTS admin_login_events (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  admin_id BIGINT UNSIGNED NOT NULL,
  username VARCHAR(80) NOT NULL,
  success BOOLEAN NOT NULL DEFAULT FALSE,
  ip_address VARCHAR(64) NULL,
  user_agent VARCHAR(500) NULL,
  reason VARCHAR(255) NULL,
  created_at DATETIME NOT NULL,
  KEY idx_admin_login_events_admin_id (admin_id), KEY idx_admin_login_events_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS alert_rules (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  name VARCHAR(120) NOT NULL,
  metric VARCHAR(60) NOT NULL,
  threshold DECIMAL(12,4) NOT NULL,
  window_min INT NOT NULL DEFAULT 5,
  channels VARCHAR(255) NULL,
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  last_triggered_at DATETIME NULL,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL,
  KEY idx_alert_rules_metric (metric), KEY idx_alert_rules_enabled (enabled)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS alert_events (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  rule_id BIGINT UNSIGNED NULL,
  metric VARCHAR(60) NOT NULL,
  severity VARCHAR(20) NOT NULL DEFAULT 'warning',
  title VARCHAR(200) NOT NULL,
  message TEXT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'open',
  resolved_by VARCHAR(100) NULL,
  resolved_at DATETIME NULL,
  created_at DATETIME NOT NULL,
  KEY idx_alert_events_status (status), KEY idx_alert_events_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS user_notes (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  user_id BIGINT UNSIGNED NOT NULL,
  operator_id VARCHAR(100) NULL,
  content TEXT NOT NULL,
  created_at DATETIME NOT NULL,
  KEY idx_user_notes_user_id (user_id), KEY idx_user_notes_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS backup_records (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  kind VARCHAR(30) NOT NULL,
  path VARCHAR(500) NULL,
  size BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL,
  error_msg TEXT NULL,
  created_by VARCHAR(100) NULL,
  created_at DATETIME NOT NULL,
  KEY idx_backup_records_status (status), KEY idx_backup_records_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
