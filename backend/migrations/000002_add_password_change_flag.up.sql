-- 000002_add_password_change_flag (up)
-- Menandai akun yang dibuat dengan kata sandi sementara. Selama flag ini true,
-- pengguna wajib mengganti kata sandi sebelum mengakses endpoint bisnis.
ALTER TABLE users
    ADD COLUMN must_change_password BOOLEAN NOT NULL DEFAULT false;
