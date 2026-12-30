-- Run on the default primary and the independent reporting database.
-- 在业务主库和独立报表库分别执行，流复制备库会自动同步业务表。
CREATE TABLE IF NOT EXISTS gbl_demo_users (
  id BIGINT PRIMARY KEY,
  name VARCHAR(80) NOT NULL
);
