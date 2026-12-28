-- Install in each participant's own MySQL schema before starting the service.
-- 启动服务前，在每个参与方自己的 MySQL 数据库中执行此脚本。
CREATE TABLE undo_log (
  branch_id BIGINT NOT NULL,
  xid VARCHAR(128) NOT NULL,
  context VARCHAR(128) NOT NULL,
  rollback_info LONGBLOB NOT NULL,
  log_status INT NOT NULL,
  log_created DATETIME(6) NOT NULL,
  log_modified DATETIME(6) NOT NULL,
  UNIQUE KEY ux_undo_log (xid, branch_id),
  KEY ix_undo_created (log_created)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
