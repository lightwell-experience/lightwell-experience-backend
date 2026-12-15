BEGIN;

DROP VIEW IF EXISTS ready_tasks;
DROP TABLE IF EXISTS task_heartbeats;
DROP TABLE IF EXISTS task_dependencies;
DROP TABLE IF EXISTS tasks;

COMMIT;
