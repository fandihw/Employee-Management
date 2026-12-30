-- 000002_add_password_change_flag (down)
ALTER TABLE users
    DROP COLUMN IF EXISTS must_change_password;
