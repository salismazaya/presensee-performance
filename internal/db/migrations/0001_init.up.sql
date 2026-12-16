CREATE TABLE users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    password TEXT NOT NULL,
    last_login INTEGER,
    is_superuser INTEGER NOT NULL DEFAULT 0,
    username TEXT NOT NULL UNIQUE,
    first_name TEXT NOT NULL DEFAULT '',
    last_name TEXT NOT NULL DEFAULT '',
    email TEXT NOT NULL DEFAULT '',
    is_staff INTEGER NOT NULL DEFAULT 0,
    is_active INTEGER NOT NULL DEFAULT 1,
    date_joined INTEGER NOT NULL,
    full_name TEXT,
    type TEXT CHECK (type IS NULL OR type IN ('wali_kelas','kesiswaan','sekretaris','guru_piket')),
    token TEXT UNIQUE,
    photo TEXT
);

CREATE TABLE kelas (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE,
    wali_kelas_id INTEGER UNIQUE REFERENCES users(id) ON DELETE RESTRICT,
    active INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE kelas_sekretaris (
    kelas_id INTEGER NOT NULL REFERENCES kelas(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (kelas_id, user_id)
);

CREATE TABLE siswa (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    fullname TEXT NOT NULL,
    kelas_id INTEGER NOT NULL REFERENCES kelas(id) ON DELETE RESTRICT,
    nis TEXT,
    nisn TEXT,
    photo TEXT
);

CREATE TABLE kunci_absensi (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    date TEXT NOT NULL,
    kelas_id INTEGER NOT NULL REFERENCES kelas(id) ON DELETE CASCADE,
    locked INTEGER NOT NULL DEFAULT 1,
    UNIQUE (kelas_id, date)
);

CREATE TABLE absensi (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    date TEXT NOT NULL,
    siswa_id INTEGER NOT NULL REFERENCES siswa(id) ON DELETE RESTRICT,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    wait_expired_at INTEGER,
    by_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    _status TEXT NOT NULL CHECK (_status IN ('hadir','sakit','izin','alfa','bolos','tunggu')),
    UNIQUE (date, siswa_id),
    CHECK (_status != 'tunggu' OR wait_expired_at IS NOT NULL)
);
CREATE INDEX idx_absensi_date ON absensi(date);
CREATE INDEX idx_absensi_siswa_date ON absensi(siswa_id, date);

CREATE TABLE absensi_sessions (
    id TEXT PRIMARY KEY,
    senin INTEGER NOT NULL DEFAULT 0,
    selasa INTEGER NOT NULL DEFAULT 0,
    rabu INTEGER NOT NULL DEFAULT 0,
    kamis INTEGER NOT NULL DEFAULT 0,
    jumat INTEGER NOT NULL DEFAULT 0,
    sabtu INTEGER NOT NULL DEFAULT 0,
    jam_masuk TEXT NOT NULL,
    jam_masuk_toleransi INTEGER NOT NULL DEFAULT 900,
    jam_keluar_mulai_absen TEXT,
    jam_keluar TEXT NOT NULL
);

CREATE TABLE absensi_session_kelas (
    session_id TEXT NOT NULL REFERENCES absensi_sessions(id) ON DELETE CASCADE,
    kelas_id INTEGER NOT NULL REFERENCES kelas(id) ON DELETE CASCADE,
    PRIMARY KEY (session_id, kelas_id)
);

CREATE TABLE data (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    nama_sekolah TEXT NOT NULL,
    logo_sekolah TEXT,
    deskripsi_sekolah TEXT,
    kop_sekolah TEXT,
    nama_aplikasi TEXT NOT NULL DEFAULT 'Presensee'
);

CREATE TABLE admin_sessions (
    token TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX idx_admin_sessions_user ON admin_sessions(user_id);

CREATE TABLE piket_pending (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    host TEXT NOT NULL,
    siswa_id INTEGER NOT NULL,
    timestamp INTEGER NOT NULL,
    type TEXT NOT NULL CHECK (type IN ('absen_masuk','absen_pulang')),
    created_at INTEGER NOT NULL
);
CREATE INDEX idx_piket_pending_host ON piket_pending(host);
