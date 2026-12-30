-- Run only in the reporting database after schema.sql. Preserve existing rows.
-- 仅在报表库执行，先运行 schema.sql，已有记录不会被覆盖。
INSERT INTO gbl_demo_users (id, name)
VALUES (9001, 'North'), (9002, 'South')
ON CONFLICT (id) DO NOTHING;
