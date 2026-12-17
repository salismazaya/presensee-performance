package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/db"
)

func (s *Server) getAbsensi(c *fiber.Ctx) error {
	loc := s.Cfg.Loc
	dateStr := c.Query("date")
	date, err := parseDateLoose(dateStr, loc)
	if err != nil {
		return fail(c, fiber.StatusForbidden, "Tanggal tidak valid")
	}
	kelasID, err := strconv.ParseInt(c.Query("kelas_id"), 10, 64)
	if err != nil {
		return fail(c, fiber.StatusNotFound, "kelas tidak ditemukan")
	}
	u := currentUser(c)

	var found bool
	if err := s.Store.Read(func(q db.DBTX) error {
		return q.QueryRowContext(context.Background(), `
			SELECT EXISTS (
				SELECT 1 FROM kelas k WHERE k.id = ? AND (
					k.wali_kelas_id = ? OR
					EXISTS (SELECT 1 FROM kelas_sekretaris ks WHERE ks.kelas_id = k.id AND ks.user_id = ?) OR
					? = 'kesiswaan'
				)
			)`, kelasID, u.ID, u.ID, u.TypeStr()).Scan(&found)
	}); err != nil {
		return err
	}
	if !found {
		return fail(c, fiber.StatusNotFound, "kelas tidak ditemukan")
	}

	result := map[string]any{}
	if err := s.Store.Read(func(q db.DBTX) error {
		rs, err := q.QueryContext(context.Background(), `
			SELECT s.id, a._status
			FROM siswa s
			LEFT JOIN absensi a ON a.siswa_id = s.id AND a.date = ?
			WHERE s.kelas_id = ?
			ORDER BY s.id`, date.Format("2006-01-02"), kelasID)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var sid int64
			var status sql.NullString
			if err := rs.Scan(&sid, &status); err != nil {
				return err
			}
			if status.Valid {
				result[fmt.Sprint(sid)] = status.String
			} else {
				result[fmt.Sprint(sid)] = nil
			}
		}
		return rs.Err()
	}); err != nil {
		return err
	}
	return ok(c, result)
}

func (s *Server) getAbsensiProgress(c *fiber.Ctx) error {
	loc := s.Cfg.Loc
	kelasID, err := strconv.ParseInt(c.Query("kelas_id"), 10, 64)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, "kelas tidak valid")
	}
	datesRaw := c.Query("dates")
	dates := splitProgressDates(datesRaw)
	if len(dates) >= 32 {
		return fail(c, fiber.StatusBadRequest, "terlalu banyak input tanggal")
	}

	parsed := make([]time.Time, 0, len(dates))
	for _, d := range dates {
		t, err := parseDateLoose(d, loc)
		if err != nil {
			return fail(c, fiber.StatusBadRequest, "gagal parsing "+d)
		}
		parsed = append(parsed, t)
	}

	var totalSiswa int
	result := fiber.Map{}
	if err := s.Store.Read(func(q db.DBTX) error {
		if err := q.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM siswa WHERE kelas_id = ?`, kelasID).Scan(&totalSiswa); err != nil {
			return err
		}
		for i, d := range dates {
			dateStr := parsed[i].Format("2006-01-02")
			var totalAbsensi, totalTidakMasuk int
			if err := q.QueryRowContext(context.Background(), `
				SELECT COUNT(*), COALESCE(SUM(CASE WHEN a._status != 'hadir' THEN 1 ELSE 0 END), 0)
				FROM absensi a JOIN siswa s ON s.id = a.siswa_id
				WHERE s.kelas_id = ? AND a.date = ?`, kelasID, dateStr).Scan(&totalAbsensi, &totalTidakMasuk); err != nil {
				return err
			}
			result[d] = fiber.Map{
				"total_tidak_masuk": totalTidakMasuk,
				"is_complete":       totalAbsensi == totalSiswa,
			}
		}
		return nil
	}); err != nil {
		return err
	}
	return ok(c, result)
}

// splitProgressDates preserves frontend values such as "Sen, 21-03-26"
// while still accepting a comma-delimited sequence of dates.
func splitProgressDates(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for i := 0; i < len(parts); i++ {
		part := strings.TrimSpace(parts[i])
		if part == "" {
			continue
		}
		if len([]rune(part)) == 3 && i+1 < len(parts) {
			next := strings.TrimSpace(parts[i+1])
			if ddmmYYRe.MatchString(next) {
				out = append(out, part+", "+next)
				i++
				continue
			}
		}
		out = append(out, part)
	}
	return out
}

var _ = errors.Is
