CREATE TABLE IF NOT EXISTS roles (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    name VARCHAR(80) NOT NULL,
    slug VARCHAR(80) NOT NULL,
    description VARCHAR(255) NOT NULL DEFAULT '',
    is_system TINYINT(1) NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uq_roles_name (name),
    UNIQUE KEY uq_roles_slug (slug)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS permissions (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    code VARCHAR(80) NOT NULL,
    name VARCHAR(120) NOT NULL,
    group_name VARCHAR(60) NOT NULL,
    description VARCHAR(255) NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (id),
    UNIQUE KEY uq_permissions_code (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS role_permissions (
    role_id BIGINT UNSIGNED NOT NULL,
    permission_id BIGINT UNSIGNED NOT NULL,
    PRIMARY KEY (role_id, permission_id),
    CONSTRAINT fk_role_permissions_role FOREIGN KEY (role_id) REFERENCES roles (id) ON DELETE CASCADE,
    CONSTRAINT fk_role_permissions_permission FOREIGN KEY (permission_id) REFERENCES permissions (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS user_sessions (
    token_hash CHAR(64) NOT NULL,
    user_id BIGINT UNSIGNED NOT NULL,
    ip_address VARCHAR(45) NULL,
    user_agent VARCHAR(255) NULL,
    expires_at DATETIME NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen_at DATETIME NULL,
    PRIMARY KEY (token_hash),
    KEY idx_user_sessions_user (user_id),
    KEY idx_user_sessions_expires (expires_at),
    CONSTRAINT fk_user_sessions_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

ALTER TABLE users
    ADD COLUMN name VARCHAR(120) NOT NULL DEFAULT '' AFTER id,
    ADD COLUMN role_id BIGINT UNSIGNED NULL AFTER password_hash,
    ADD COLUMN is_active TINYINT(1) NOT NULL DEFAULT 1 AFTER wa_number,
    ADD COLUMN last_login_at DATETIME NULL AFTER is_active,
    ADD KEY idx_users_role (role_id),
    ADD CONSTRAINT fk_users_role FOREIGN KEY (role_id) REFERENCES roles (id) ON DELETE SET NULL;

INSERT INTO roles (name, slug, description, is_system) VALUES
    ('Administrator', 'admin', 'Akses penuh ke seluruh fitur, pengaturan, dan manajemen pengguna.', 1),
    ('Operator', 'operator', 'Mengelola perangkat dan ONU serta memantau seluruh dashboard.', 1),
    ('Viewer', 'viewer', 'Hanya melihat data monitoring tanpa mengubah konfigurasi.', 1);

-- Akun yang sudah ada sebelum RBAC aktif (jika ada) diberi peran admin agar
-- tidak terkunci tanpa hak akses; instalasi baru tidak terpengaruh.
UPDATE users
SET role_id = (SELECT id FROM roles WHERE slug = 'admin')
WHERE role_id IS NULL;

INSERT INTO permissions (code, name, group_name, description) VALUES
    ('dashboard.view', 'Lihat Dashboard', 'Monitoring', 'Melihat ringkasan perangkat, trafik, dan kesehatan ping di dashboard.'),
    ('devices.view', 'Lihat Perangkat', 'Monitoring', 'Melihat daftar dan detail perangkat beserta metriknya.'),
    ('devices.manage', 'Kelola Perangkat', 'Monitoring', 'Menambah, mengubah, menghapus, dan menguji koneksi perangkat.'),
    ('onus.view', 'Lihat ONU OLT', 'Monitoring', 'Melihat daftar ONU pada perangkat OLT.'),
    ('onus.manage', 'Kelola ONU OLT', 'Monitoring', 'Menyinkronkan ONU dan mengubah alias ONU.'),
    ('alerts.view', 'Lihat Notifikasi', 'Monitoring', 'Melihat riwayat notifikasi ONU, interface, dan anomali.'),
    ('anomalies.view', 'Lihat Anomali', 'Monitoring', 'Melihat laporan anomali flapping dan intermitten.'),
    ('settings.view', 'Lihat Pengaturan', 'Pengaturan', 'Melihat pengaturan umum, brand, dan kanal notifikasi.'),
    ('settings.manage', 'Kelola Pengaturan', 'Pengaturan', 'Mengubah pengaturan brand dan kanal notifikasi.'),
    ('users.view', 'Lihat Pengguna', 'RBAC', 'Melihat daftar pengguna dan perannya.'),
    ('users.manage', 'Kelola Pengguna', 'RBAC', 'Menambah, mengubah, menonaktifkan, dan menghapus pengguna.'),
    ('roles.view', 'Lihat Peran & Hak Akses', 'RBAC', 'Melihat daftar peran dan hak aksesnya.'),
    ('roles.manage', 'Kelola Peran & Hak Akses', 'RBAC', 'Membuat dan mengubah peran beserta hak aksesnya.');

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p WHERE r.slug = 'admin';

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p
    ON p.code IN (
        'dashboard.view', 'devices.view', 'devices.manage',
        'onus.view', 'onus.manage', 'alerts.view', 'anomalies.view'
    )
WHERE r.slug = 'operator';

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p
    ON p.code IN (
        'dashboard.view', 'devices.view', 'onus.view', 'alerts.view', 'anomalies.view'
    )
WHERE r.slug = 'viewer';
