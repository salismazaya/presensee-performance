package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/db"
)

var monthNames = []string{
	"Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

func localizeMonth(m int) (string, error) {
	if m < 1 || m > 12 {
		return "", errors.New("month not found")
	}
	return monthNames[m-1], nil
}

func (s *Server) me(c *fiber.Ctx) error {
	u := currentUser(c)
	var kelas sql.NullInt64
	err := s.Store.Read(func(q db.DBTX) error {
		return q.QueryRowContext(context.Background(), `
			SELECT k.id FROM kelas k
			WHERE k.active = 1 AND (
				k.wali_kelas_id = ? OR
				EXISTS (SELECT 1 FROM kelas_sekretaris ks WHERE ks.kelas_id = k.id AND ks.user_id = ?) OR
				? = 'kesiswaan'
			)
			ORDER BY k.id LIMIT 1`, u.ID, u.ID, u.TypeStr()).Scan(&kelas)
	})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var kelasVal any
	if kelas.Valid {
		kelasVal = kelas.Int64
	}
	return ok(c, fiber.Map{
		"username": u.Username,
		"type":     nullString(u.Type),
		"kelas":    kelasVal,
	})
}

func (s *Server) getBulan(c *fiber.Ctx) error {
	u := currentUser(c)
	query := `
		SELECT DISTINCT substr(a.date, 6, 2) AS bln, substr(a.date, 1, 4) AS thn
		FROM absensi a
		JOIN siswa s ON s.id = a.siswa_id
		JOIN kelas k ON k.id = s.kelas_id`
	args := []any{}
	if u.TypeStr() != "kesiswaan" {
		query += ` WHERE k.wali_kelas_id = ? OR EXISTS (
			SELECT 1 FROM kelas_sekretaris ks WHERE ks.kelas_id = k.id AND ks.user_id = ?)`
		args = append(args, u.ID, u.ID)
	}
	query += ` ORDER BY thn, bln`

	type row struct {
		bln string
		thn string
	}
	var rows []row
	if err := s.Store.Read(func(q db.DBTX) error {
		rs, err := q.QueryContext(context.Background(), query, args...)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var r row
			if err := rs.Scan(&r.bln, &r.thn); err != nil {
				return err
			}
			rows = append(rows, r)
		}
		return rs.Err()
	}); err != nil {
		return err
	}

	hasil := make([]fiber.Map, 0, len(rows))
	for _, r := range rows {
		month := atoi(r.bln)
		year := atoi(r.thn)
		name, err := localizeMonth(month)
		if err != nil {
			return err
		}
		yy := r.thn
		if len(yy) > 2 {
			yy = yy[len(yy)-2:]
		}
		hasil = append(hasil, fiber.Map{
			"bulan":          fmt.Sprintf("%02d-%s", month, yy),
			"bulan_humanize": fmt.Sprintf("%s %d", name, year),
		})
	}
	return ok(c, hasil)
}

func (s *Server) getSiswas(c *fiber.Ctx) error {
	u := currentUser(c)
	if u.TypeStr() != "guru_piket" {
		return fail(c, fiber.StatusForbidden, "Forbidden")
	}
	results := fiber.Map{}
	err := s.Store.Read(func(q db.DBTX) error {
		rs, err := q.QueryContext(context.Background(), `
			SELECT s.id, s.fullname, k.name, k.id
			FROM siswa s JOIN kelas k ON k.id = s.kelas_id
			WHERE k.active = 1 ORDER BY s.id`)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var id, kelasID int64
			var name, kelasName string
			if err := rs.Scan(&id, &name, &kelasName, &kelasID); err != nil {
				return err
			}
			results[fmt.Sprint(id)] = fiber.Map{
				"name":     name,
				"kelas":    kelasName,
				"kelas_id": kelasID,
			}
		}
		return rs.Err()
	})
	if err != nil {
		return err
	}
	return ok(c, results)
}

type jadwalSession struct {
	id                  string
	days                [6]bool
	jamMasuk            string
	toleransi           int64
	jamKeluarMulaiAbsen sql.NullString
	jamKeluar           string
}

func hhmm(v string) string {
	if len(v) >= 5 {
		return v[:5]
	}
	return v
}

func jamMasukSampai(sess jadwalSession) string {
	t, err := time.Parse("15:04:05", sess.jamMasuk)
	if err != nil {
		t, err = time.Parse("15:04", sess.jamMasuk)
		if err != nil {
			return hhmm(sess.jamMasuk)
		}
	}
	total := int64(t.Hour()*3600+t.Minute()*60+t.Second()) + sess.toleransi
	total = ((total % 86400) + 86400) % 86400
	return fmt.Sprintf("%02d:%02d", total/3600, (total%3600)/60)
}

func (s *Server) getJadwal(c *fiber.Ctx) error {
	u := currentUser(c)
	if u.TypeStr() != "guru_piket" {
		return fail(c, fiber.StatusForbidden, "Forbidden")
	}
	days := []string{"senin", "selasa", "rabu", "kamis", "jumat", "sabtu"}

	type kelasRow struct {
		id   int64
		name string
	}
	var kelass []kelasRow
	sessionsByKelas := map[int64][]jadwalSession{}

	err := s.Store.Read(func(q db.DBTX) error {
		rs, err := q.QueryContext(context.Background(), `SELECT id, name FROM kelas WHERE active = 1 ORDER BY id`)
		if err != nil {
			return err
		}
		for rs.Next() {
			var k kelasRow
			if err := rs.Scan(&k.id, &k.name); err != nil {
				rs.Close()
				return err
			}
			kelass = append(kelass, k)
		}
		rs.Close()
		if err := rs.Err(); err != nil {
			return err
		}

		rs2, err := q.QueryContext(context.Background(), `
			SELECT s.id, s.senin, s.selasa, s.rabu, s.kamis, s.jumat, s.sabtu,
			       s.jam_masuk, s.jam_masuk_toleransi, s.jam_keluar_mulai_absen, s.jam_keluar,
			       sk.kelas_id
			FROM absensi_sessions s
			JOIN absensi_session_kelas sk ON sk.session_id = s.id
			ORDER BY s.rowid`)
		if err != nil {
			return err
		}
		defer rs2.Close()
		for rs2.Next() {
			var sess jadwalSession
			var kelasID int64
			if err := rs2.Scan(&sess.id, &sess.days[0], &sess.days[1], &sess.days[2],
				&sess.days[3], &sess.days[4], &sess.days[5],
				&sess.jamMasuk, &sess.toleransi, &sess.jamKeluarMulaiAbsen, &sess.jamKeluar, &kelasID); err != nil {
				return err
			}
			sessionsByKelas[kelasID] = append(sessionsByKelas[kelasID], sess)
		}
		return rs2.Err()
	})
	if err != nil {
		return err
	}

	results := fiber.Map{}
	for _, k := range kelass {
		entry := fiber.Map{"name": k.name}
		for i, day := range days {
			var found *jadwalSession
			for j := range sessionsByKelas[k.id] {
				if sessionsByKelas[k.id][j].days[i] {
					found = &sessionsByKelas[k.id][j]
					break
				}
			}
			if found == nil {
				entry[day] = nil
				continue
			}
			jamKeluar := ""
			if found.jamKeluarMulaiAbsen.Valid && found.jamKeluarMulaiAbsen.String != "" {
				jamKeluar = found.jamKeluarMulaiAbsen.String
			} else {
				jamKeluar = found.jamKeluar
			}
			entry[day] = fiber.Map{
				"jam_masuk":        hhmm(found.jamMasuk),
				"jam_masuk_sampai": jamMasukSampai(*found),
				"jam_keluar":       hhmm(jamKeluar),
			}
		}
		results[fmt.Sprint(k.id)] = entry
	}
	return ok(c, results)
}

func parseDateLoose(s string, loc *time.Location) (time.Time, error) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, ", "); i >= 0 {
		s = strings.TrimSpace(s[i+2:])
	}
	return parseRaw(s, loc)
}
