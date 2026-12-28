-- Use only the two demo schemas. Run once, without --force.
-- 仅操作两个示例数据库。执行一次即可，请勿使用 --force。
USE mall_order;

CREATE TABLE gbl_nacos_orders (
  id BIGINT PRIMARY KEY,
  quantity INT NOT NULL
) ENGINE=InnoDB;

CREATE TABLE gbl_nacos_undo_log (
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

USE mall_product;

CREATE TABLE gbl_nacos_stock (
  id BIGINT PRIMARY KEY,
  available INT NOT NULL
) ENGINE=InnoDB;

INSERT INTO gbl_nacos_stock (id, available) VALUES (1, 10);

CREATE TABLE gbl_nacos_undo_log (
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
