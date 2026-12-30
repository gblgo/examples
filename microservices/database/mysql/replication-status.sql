-- Run on each MySQL 8 replica. Both receiver and applier should be ON.
-- 在两台 MySQL 8 从库分别执行。接收与回放线程都应为 ON。
SELECT @@server_uuid AS node_uuid, @@port AS port, @@super_read_only AS protected,
       @@global.gtid_executed AS executed_gtids;

SELECT c.channel_name, c.source_uuid, c.service_state AS receiver,
       a.service_state AS applier, c.last_error_number AS receiver_error
FROM performance_schema.replication_connection_status AS c
JOIN performance_schema.replication_applier_status AS a USING (channel_name);

-- Check for apply errors even when the network connection is healthy.
-- 即使接收线程正常，也要检查回放错误。
SELECT channel_name, worker_id, last_error_number
FROM performance_schema.replication_applier_status_by_worker
WHERE last_error_number <> 0;

-- Compare the count before and after four calls to the same read endpoint.
-- 对同一个读接口连续请求四次，比较请求前后的计数差值。
-- Replace these demo accounts if your deployment uses different names.
-- 如部署使用其他账号，请替换这里的示例用户名。
SELECT COALESCE(SUM(count_star), 0) AS application_reads
FROM performance_schema.events_statements_summary_by_user_by_event_name
WHERE user IN ('gbl_writer', 'gbl_reader') AND event_name = 'statement/sql/select';
