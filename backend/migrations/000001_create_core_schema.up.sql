-- 000001_create_core_schema (up)
-- Skema inti sesuai erd.md. Semua timestamp disimpan sebagai TIMESTAMPTZ (UTC)
-- dan tanggal kerja disimpan terpisah sebagai DATE.

-- teams.created_by -> users.id ditambahkan setelah tabel users dibuat
-- karena relasinya melingkar.
CREATE TABLE teams (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL,
    description TEXT,
    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT teams_name_not_blank CHECK (length(btrim(name)) > 0)
);

CREATE UNIQUE INDEX teams_name_lower_uidx ON teams (lower(name));

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(150) NOT NULL,
    email VARCHAR(255) NOT NULL,
    password_hash TEXT,
    role VARCHAR(20) NOT NULL,
    status VARCHAR(30) NOT NULL DEFAULT 'pending_activation',
    employee_code VARCHAR(50),
    position VARCHAR(150),
    team_id UUID,
    manager_id UUID,
    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT users_team_id_fkey FOREIGN KEY (team_id) REFERENCES teams (id) ON DELETE RESTRICT,
    CONSTRAINT users_name_not_blank CHECK (length(btrim(name)) > 0),
    CONSTRAINT users_email_lowercase CHECK (email = lower(btrim(email))),
    CONSTRAINT users_role_check CHECK (role IN ('karyawan', 'manajer', 'admin_hr')),
    CONSTRAINT users_status_check CHECK (status IN ('pending_activation', 'active', 'inactive')),
    CONSTRAINT users_manager_not_self CHECK (manager_id IS NULL OR manager_id <> id),
    CONSTRAINT users_manajer_requires_team CHECK (role <> 'manajer' OR team_id IS NOT NULL)
);

ALTER TABLE teams
    ADD CONSTRAINT teams_created_by_fkey
    FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE RESTRICT;

ALTER TABLE users
    ADD CONSTRAINT users_manager_id_fkey
    FOREIGN KEY (manager_id) REFERENCES users (id) ON DELETE RESTRICT;

ALTER TABLE users
    ADD CONSTRAINT users_created_by_fkey
    FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE RESTRICT;

CREATE UNIQUE INDEX users_email_lower_uidx ON users (lower(email));
CREATE UNIQUE INDEX users_employee_code_lower_uidx ON users (lower(employee_code))
    WHERE employee_code IS NOT NULL;
CREATE INDEX users_team_id_idx ON users (team_id);
CREATE INDEX users_manager_id_idx ON users (manager_id);

CREATE TABLE organization_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1,
    timezone VARCHAR(64) NOT NULL DEFAULT 'Asia/Jakarta',
    updated_by UUID,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT organization_settings_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT organization_settings_singleton CHECK (id = 1),
    CONSTRAINT organization_settings_timezone_not_blank CHECK (length(btrim(timezone)) > 0)
);

INSERT INTO organization_settings (id, timezone) VALUES (1, 'Asia/Jakarta');

CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    token_hash CHAR(64) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    last_seen_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT sessions_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT sessions_token_hash_key UNIQUE (token_hash),
    CONSTRAINT sessions_token_hash_hex CHECK (token_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT sessions_expiry_after_creation CHECK (expires_at > created_at)
);

CREATE INDEX sessions_user_id_idx ON sessions (user_id);
CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);

CREATE TABLE account_activation_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    token_hash CHAR(64) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT account_activation_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT account_activation_tokens_created_by_fkey FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT account_activation_tokens_token_hash_key UNIQUE (token_hash),
    CONSTRAINT account_activation_tokens_token_hash_hex CHECK (token_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT account_activation_tokens_expiry_after_creation CHECK (expires_at > created_at)
);

CREATE INDEX account_activation_tokens_user_id_idx ON account_activation_tokens (user_id);
CREATE INDEX account_activation_tokens_unused_idx ON account_activation_tokens (user_id)
    WHERE used_at IS NULL;

CREATE TABLE work_schedules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    scope VARCHAR(20) NOT NULL,
    user_id UUID,
    work_start TIME NOT NULL,
    work_end TIME NOT NULL,
    late_tolerance_minutes SMALLINT NOT NULL DEFAULT 0,
    work_days SMALLINT[] NOT NULL,
    timezone VARCHAR(64),
    effective_from DATE NOT NULL,
    effective_to DATE,
    created_by UUID NOT NULL,
    updated_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT work_schedules_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT work_schedules_created_by_fkey FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT work_schedules_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT work_schedules_scope_check CHECK (scope IN ('organization', 'individual')),
    CONSTRAINT work_schedules_organization_shape CHECK (
        scope <> 'organization'
        OR (user_id IS NULL AND timezone IS NOT NULL AND length(btrim(timezone)) > 0)
    ),
    CONSTRAINT work_schedules_individual_shape CHECK (
        scope <> 'individual'
        OR (user_id IS NOT NULL AND timezone IS NULL)
    ),
    CONSTRAINT work_schedules_effective_range CHECK (effective_to IS NULL OR effective_to > effective_from),
    CONSTRAINT work_schedules_tolerance_range CHECK (late_tolerance_minutes BETWEEN 0 AND 240),
    CONSTRAINT work_schedules_work_days_valid CHECK (
        cardinality(work_days) > 0
        AND work_days <@ ARRAY[1, 2, 3, 4, 5, 6, 7]::SMALLINT[]
        AND array_position(work_days, NULL) IS NULL
    )
);

CREATE UNIQUE INDEX work_schedules_organization_open_uidx ON work_schedules (scope)
    WHERE scope = 'organization' AND effective_to IS NULL;
CREATE UNIQUE INDEX work_schedules_individual_open_uidx ON work_schedules (user_id)
    WHERE scope = 'individual' AND effective_to IS NULL;
CREATE INDEX work_schedules_user_effective_idx ON work_schedules (user_id, effective_from DESC)
    WHERE scope = 'individual';

CREATE TABLE attendances (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    work_date DATE NOT NULL,
    check_in_at TIMESTAMPTZ NOT NULL,
    check_out_at TIMESTAMPTZ,
    status VARCHAR(20) NOT NULL,
    source VARCHAR(30) NOT NULL DEFAULT 'web',
    work_schedule_id UUID NOT NULL,
    schedule_scope VARCHAR(20) NOT NULL,
    scheduled_start TIME NOT NULL,
    scheduled_end TIME NOT NULL,
    late_tolerance_minutes SMALLINT NOT NULL,
    timezone VARCHAR(64) NOT NULL,
    has_correction BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT attendances_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT attendances_work_schedule_id_fkey FOREIGN KEY (work_schedule_id) REFERENCES work_schedules (id) ON DELETE RESTRICT,
    CONSTRAINT attendances_user_work_date_key UNIQUE (user_id, work_date),
    CONSTRAINT attendances_status_check CHECK (status IN ('sudah_check_in', 'terlambat')),
    CONSTRAINT attendances_source_check CHECK (source IN ('web', 'koreksi_manual', 'koreksi_pengajuan')),
    CONSTRAINT attendances_schedule_scope_check CHECK (schedule_scope IN ('organization', 'individual')),
    CONSTRAINT attendances_checkout_after_checkin CHECK (check_out_at IS NULL OR check_out_at > check_in_at),
    CONSTRAINT attendances_tolerance_range CHECK (late_tolerance_minutes BETWEEN 0 AND 240)
);

CREATE INDEX attendances_work_date_status_idx ON attendances (work_date, status);
CREATE INDEX attendances_user_work_date_desc_idx ON attendances (user_id, work_date DESC);

CREATE TABLE correction_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    employee_id UUID NOT NULL,
    attendance_id UUID,
    work_date DATE NOT NULL,
    problem_type VARCHAR(30) NOT NULL,
    proposed_check_in_at TIMESTAMPTZ,
    proposed_check_out_at TIMESTAMPTZ,
    reason TEXT NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'menunggu',
    created_by UUID NOT NULL,
    reviewed_by UUID,
    decision_note TEXT,
    decided_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT correction_requests_employee_id_fkey FOREIGN KEY (employee_id) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT correction_requests_attendance_id_fkey FOREIGN KEY (attendance_id) REFERENCES attendances (id) ON DELETE RESTRICT,
    CONSTRAINT correction_requests_created_by_fkey FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT correction_requests_reviewed_by_fkey FOREIGN KEY (reviewed_by) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT correction_requests_problem_type_check CHECK (
        problem_type IN ('lupa_check_in', 'lupa_check_out', 'waktu_tercatat_keliru', 'lainnya')
    ),
    CONSTRAINT correction_requests_status_check CHECK (status IN ('menunggu', 'disetujui', 'ditolak')),
    CONSTRAINT correction_requests_reason_not_blank CHECK (length(btrim(reason)) > 0),
    CONSTRAINT correction_requests_proposed_time_order CHECK (
        proposed_check_in_at IS NULL
        OR proposed_check_out_at IS NULL
        OR proposed_check_out_at > proposed_check_in_at
    ),
    CONSTRAINT correction_requests_decision_consistency CHECK (
        (status = 'menunggu' AND reviewed_by IS NULL AND decided_at IS NULL)
        OR (status IN ('disetujui', 'ditolak') AND reviewed_by IS NOT NULL AND decided_at IS NOT NULL)
    )
);

CREATE UNIQUE INDEX correction_requests_pending_uidx
    ON correction_requests (employee_id, work_date, problem_type)
    WHERE status = 'menunggu';
CREATE INDEX correction_requests_status_work_date_idx ON correction_requests (status, work_date);
CREATE INDEX correction_requests_employee_id_idx ON correction_requests (employee_id);
CREATE INDEX correction_requests_created_by_idx ON correction_requests (created_by);

CREATE TABLE correction_request_histories (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    correction_request_id UUID NOT NULL,
    action VARCHAR(20) NOT NULL,
    actor_id UUID NOT NULL,
    changes JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT correction_request_histories_request_id_fkey
        FOREIGN KEY (correction_request_id) REFERENCES correction_requests (id) ON DELETE RESTRICT,
    CONSTRAINT correction_request_histories_actor_id_fkey
        FOREIGN KEY (actor_id) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT correction_request_histories_action_check
        CHECK (action IN ('created', 'updated', 'approved', 'rejected'))
);

CREATE INDEX correction_request_histories_request_created_idx
    ON correction_request_histories (correction_request_id, created_at);

CREATE TABLE attendance_audit_logs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    attendance_id UUID NOT NULL,
    actor_id UUID NOT NULL,
    action VARCHAR(30) NOT NULL,
    old_check_in_at TIMESTAMPTZ,
    new_check_in_at TIMESTAMPTZ,
    old_check_out_at TIMESTAMPTZ,
    new_check_out_at TIMESTAMPTZ,
    old_status VARCHAR(20),
    new_status VARCHAR(20),
    reason TEXT NOT NULL,
    correction_request_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT attendance_audit_logs_attendance_id_fkey
        FOREIGN KEY (attendance_id) REFERENCES attendances (id) ON DELETE RESTRICT,
    CONSTRAINT attendance_audit_logs_actor_id_fkey
        FOREIGN KEY (actor_id) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT attendance_audit_logs_correction_request_id_fkey
        FOREIGN KEY (correction_request_id) REFERENCES correction_requests (id) ON DELETE RESTRICT,
    CONSTRAINT attendance_audit_logs_action_check
        CHECK (action IN ('koreksi_manual', 'koreksi_pengajuan')),
    CONSTRAINT attendance_audit_logs_old_status_check
        CHECK (old_status IS NULL OR old_status IN ('sudah_check_in', 'terlambat')),
    CONSTRAINT attendance_audit_logs_new_status_check
        CHECK (new_status IS NULL OR new_status IN ('sudah_check_in', 'terlambat')),
    CONSTRAINT attendance_audit_logs_reason_not_blank
        CHECK (length(btrim(reason)) > 0)
);

CREATE INDEX attendance_audit_logs_attendance_created_idx
    ON attendance_audit_logs (attendance_id, created_at);

CREATE TABLE work_schedule_audit_logs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    work_schedule_id UUID NOT NULL,
    scope VARCHAR(20) NOT NULL,
    employee_id UUID,
    actor_id UUID NOT NULL,
    before_values JSONB,
    after_values JSONB,
    effective_from DATE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT work_schedule_audit_logs_work_schedule_id_fkey
        FOREIGN KEY (work_schedule_id) REFERENCES work_schedules (id) ON DELETE RESTRICT,
    CONSTRAINT work_schedule_audit_logs_employee_id_fkey
        FOREIGN KEY (employee_id) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT work_schedule_audit_logs_actor_id_fkey
        FOREIGN KEY (actor_id) REFERENCES users (id) ON DELETE RESTRICT,
    CONSTRAINT work_schedule_audit_logs_scope_check
        CHECK (scope IN ('organization', 'individual')),
    CONSTRAINT work_schedule_audit_logs_employee_shape CHECK (
        (scope = 'organization' AND employee_id IS NULL)
        OR (scope = 'individual' AND employee_id IS NOT NULL)
    )
);

CREATE INDEX work_schedule_audit_logs_employee_created_idx
    ON work_schedule_audit_logs (employee_id, created_at);
CREATE INDEX work_schedule_audit_logs_schedule_created_idx
    ON work_schedule_audit_logs (work_schedule_id, created_at);
