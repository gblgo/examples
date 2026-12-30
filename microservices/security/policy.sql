-- Run once against a new demo database before starting the service.
-- 仅在全新的示例数据库中执行一次，然后启动服务。
CREATE TABLE casbin_rule (
    id INTEGER PRIMARY KEY,
    ptype TEXT NOT NULL,
    v0 TEXT, v1 TEXT, v2 TEXT, v3 TEXT, v4 TEXT, v5 TEXT
);

INSERT INTO casbin_rule (id, ptype, v0, v1, v2) VALUES
    (1, 'p', 'reader', '/orders/:id', 'GET'),
    (2, 'g', 'alice', 'reader', NULL);
