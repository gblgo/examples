-- Only AT requires an undo log in each participating PostgreSQL database.
-- 仅 AT 需要在每个参与的 PostgreSQL 数据库中建立回滚日志表。
CREATE TABLE undo_log (
  branch_id BIGINT NOT NULL,
  xid VARCHAR(128) NOT NULL,
  context VARCHAR(128) NOT NULL,
  rollback_info BYTEA NOT NULL,
  log_status INTEGER NOT NULL,
  log_created TIMESTAMP(6) NOT NULL,
  log_modified TIMESTAMP(6) NOT NULL,
  UNIQUE (xid, branch_id)
);
CREATE INDEX ix_undo_created ON undo_log (log_created);
