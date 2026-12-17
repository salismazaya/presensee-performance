package api

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/db"
)

func sqlQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func roleKelasWhere(u *User) (string, []any) {
	switch u.TypeStr() {
	case "kesiswaan":
		return "k.active = 1", nil
	case "wali_kelas":
		return "k.active = 1 AND k.wali_kelas_id = ?", []any{u.ID}
	case "sekretaris":
		return "k.active = 1 AND EXISTS (SELECT 1 FROM kelas_sekretaris ks WHERE ks.kelas_id = k.id AND ks.user_id = ?)", []any{u.ID}
	default:
		return "0", nil
	}
}

const dumpDDL = `CREATE TABLE kelas (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL
);
CREATE TABLE siswa (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    fullname TEXT NOT NULL,
    kelas_id INTEGER NOT NULL,
    FOREIGN KEY (kelas_id) REFERENCES kelas(id) ON DELETE RESTRICT
);
CREATE TABLE absensi (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    date DATE NOT NULL,
    siswa_id INTEGER NOT NULL,
    status TEXT NOT NULL,
    previous_status TEXT,
    updated_at INTEGER,
    FOREIGN KEY (siswa_id) REFERENCES siswa(id) ON DELETE RESTRICT,
    UNIQUE(date, siswa_id)
);
CREATE TABLE kunci_absensi (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    date DATE NOT NULL,
    kelas_id INTEGER NOT NULL
);
CREATE TABLE kelas_sekretaris (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    kelas_id INTEGER NOT NULL,
    siswa_id INTEGER NOT NULL,
    FOREIGN KEY (kelas_id) REFERENCES kelas(id) ON DELETE CASCADE,
    FOREIGN KEY (siswa_id) REFERENCES siswa(id) ON DELETE CASCADE,
    UNIQUE(kelas_id, siswa_id)
);`

const dumpSchemaVersion = "2"

func (s *Server) dbVersion(c *fiber.Ctx) error {
	return c.SendString(dumpSchemaVersion)
}

func (s *Server) getData(c *fiber.Ctx) error {
	u := currentUser(c)
	where, whereArgs := roleKelasWhere(u)
	now := time.Now().Unix()

	var b strings.Builder
	b.WriteString("BEGIN;\n")
	b.WriteString(dumpDDL)
	b.WriteString("\n")

	err := s.Store.Read(func(q db.DBTX) error {
		// kelas
		rs, err := q.QueryContext(context.Background(),
			`SELECT k.id, k.name FROM kelas k WHERE `+where+` ORDER BY k.id`, whereArgs...)
		if err != nil {
			return err
		}
		for rs.Next() {
			var id int64
			var name string
			if err := rs.Scan(&id, &name); err != nil {
				rs.Close()
				return err
			}
			fmt.Fprintf(&b, "INSERT INTO kelas (id, name) VALUES (%d, %s);\n", id, sqlQuote(name))
		}
		rs.Close()
		if err := rs.Err(); err != nil {
			return err
		}

		// siswa
		rs2, err := q.QueryContext(context.Background(),
			`SELECT s.id, s.fullname, s.kelas_id FROM siswa s JOIN kelas k ON k.id = s.kelas_id WHERE `+where+` ORDER BY s.id`, whereArgs...)
		if err != nil {
			return err
		}
		for rs2.Next() {
			var id, kelasID int64
			var name string
			if err := rs2.Scan(&id, &name, &kelasID); err != nil {
				rs2.Close()
				return err
			}
			fmt.Fprintf(&b, "INSERT INTO siswa (id, fullname, kelas_id) VALUES (%d, %s, %d);\n", id, sqlQuote(name), kelasID)
		}
		rs2.Close()
		if err := rs2.Err(); err != nil {
			return err
		}

		// absensi (effective status)
		args := append([]any{now}, whereArgs...)
		rs3, err := q.QueryContext(context.Background(), `
			SELECT a.id, a.date, a.siswa_id,
			       CASE WHEN a._status != 'tunggu' THEN a._status
			            WHEN a.wait_expired_at IS NOT NULL AND a.wait_expired_at <= ? THEN 'bolos'
			            ELSE 'tunggu' END,
			       a.updated_at
			FROM absensi a
			JOIN siswa s ON s.id = a.siswa_id
			JOIN kelas k ON k.id = s.kelas_id
			WHERE `+where+` ORDER BY a.id`, args...)
		if err != nil {
			return err
		}
		for rs3.Next() {
			var id, siswaID, updatedAt int64
			var date, status string
			if err := rs3.Scan(&id, &date, &siswaID, &status, &updatedAt); err != nil {
				rs3.Close()
				return err
			}
			fmt.Fprintf(&b, "INSERT INTO absensi (id, date, siswa_id, status, updated_at) VALUES (%d, %s, %d, %s, %d);\n",
				id, sqlQuote(date), siswaID, sqlQuote(status), updatedAt)
		}
		rs3.Close()
		if err := rs3.Err(); err != nil {
			return err
		}

		// kunci
		rs4, err := q.QueryContext(context.Background(), `
			SELECT l.id, l.date, l.kelas_id FROM kunci_absensi l
			JOIN kelas k ON k.id = l.kelas_id
			WHERE l.locked = 1 AND `+where+` ORDER BY l.id`, whereArgs...)
		if err != nil {
			return err
		}
		defer rs4.Close()
		for rs4.Next() {
			var id, kelasID int64
			var date string
			if err := rs4.Scan(&id, &date, &kelasID); err != nil {
				return err
			}
			fmt.Fprintf(&b, "INSERT INTO kunci_absensi (id, date, kelas_id) VALUES (%d, %s, %d);\n", id, sqlQuote(date), kelasID)
		}
		return rs4.Err()
	})
	if err != nil {
		return err
	}
	b.WriteString("COMMIT;")
	c.Set("Content-Type", "text/plain; charset=utf-8")
	c.Set("X-DB-Version", dumpSchemaVersion)
	return c.SendString(b.String())
}

var _ = sql.ErrNoRows
