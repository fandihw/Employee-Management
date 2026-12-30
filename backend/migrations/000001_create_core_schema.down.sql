-- 000001_create_core_schema (down)
-- Hapus dalam urutan terbalik dari dependensi foreign key.

DROP TABLE IF EXISTS work_schedule_audit_logs;
DROP TABLE IF EXISTS attendance_audit_logs;
DROP TABLE IF EXISTS correction_request_histories;
DROP TABLE IF EXISTS correction_requests;
DROP TABLE IF EXISTS attendances;
DROP TABLE IF EXISTS work_schedules;
DROP TABLE IF EXISTS account_activation_tokens;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS organization_settings;

-- Putus relasi melingkar teams <-> users sebelum menghapus tabel.
ALTER TABLE teams DROP CONSTRAINT IF EXISTS teams_created_by_fkey;
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_manager_id_fkey;
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_created_by_fkey;

DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS teams;
