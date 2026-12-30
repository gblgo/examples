-- A separate MySQL schema for Seata Go v2.2.0 state definitions and history.
-- 为 Seata Go v2.2.0 的状态机定义和执行记录创建独立的 MySQL 库。
CREATE TABLE seata_state_machine_def (
  id VARCHAR(128) PRIMARY KEY,
  tenant_id VARCHAR(128) NOT NULL,
  app_name VARCHAR(128) NOT NULL,
  name VARCHAR(128) NOT NULL,
  status VARCHAR(24) NOT NULL,
  gmt_create DATETIME(6) NOT NULL,
  ver VARCHAR(16) NOT NULL,
  type VARCHAR(20),
  content LONGTEXT,
  recover_strategy VARCHAR(16),
  comment_ VARCHAR(255),
  INDEX ix_machine_version (tenant_id, name, gmt_create)
) ENGINE=InnoDB;

CREATE TABLE seata_state_machine_inst (
  id VARCHAR(128) PRIMARY KEY,
  machine_id VARCHAR(128) NOT NULL,
  tenant_id VARCHAR(128) NOT NULL,
  parent_id VARCHAR(128),
  business_key VARCHAR(128),
  gmt_started DATETIME(6) NOT NULL,
  gmt_end DATETIME(6),
  status VARCHAR(24),
  compensation_status VARCHAR(24),
  is_running SMALLINT,
  gmt_updated DATETIME(6) NOT NULL,
  start_params LONGTEXT,
  end_params LONGTEXT,
  excep BLOB,
  UNIQUE KEY ux_machine_order (tenant_id, business_key)
) ENGINE=InnoDB;

CREATE TABLE seata_state_inst (
  id VARCHAR(128) NOT NULL,
  machine_inst_id VARCHAR(128) NOT NULL,
  name VARCHAR(128) NOT NULL,
  type VARCHAR(20),
  business_key VARCHAR(128),
  service_name VARCHAR(128),
  service_method VARCHAR(128),
  service_type VARCHAR(16),
  is_for_update SMALLINT,
  gmt_started DATETIME(6) NOT NULL,
  gmt_end DATETIME(6),
  gmt_updated DATETIME(6),
  status VARCHAR(24) NOT NULL,
  state_id_compensated_for VARCHAR(128),
  state_id_retried_for VARCHAR(128),
  input_params LONGTEXT,
  output_params LONGTEXT,
  excep BLOB,
  PRIMARY KEY (id, machine_inst_id),
  INDEX ix_state_history (machine_inst_id, gmt_started)
) ENGINE=InnoDB;
