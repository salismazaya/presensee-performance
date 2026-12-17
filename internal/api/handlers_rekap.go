package api

import (
	"context"
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/db"
	"github.com/salismazaya/presensee-performance/internal/rekap"
)

func (s *Server) getRekap(c *fiber.Ctx) error {
	bulan, err := strconv.Atoi(c.Query("bulan"))
	if err != nil || bulan < 1 || bulan > 12 {
		return fail(c, fiber.StatusBadRequest, "bulan tidak valid")
	}
	kelasID, err := strconv.ParseInt(c.Query("kelas"), 10, 64)
	if err != nil {
		return fail(c, fiber.StatusNotFound, "kelas not found")
	}
	tahun, err := strconv.Atoi(c.Query("tahun"))
	if err != nil {
		return fail(c, fiber.StatusBadRequest, "tahun tidak valid")
	}
	if tahun <= 99 {
		tahun += 2000
	}

	u := currentUser(c)
	loc := s.Cfg.Loc

	var kelasName string
	var canAccess bool
	err = s.Store.Read(func(q db.DBTX) error {
		err := q.QueryRowContext(context.Background(), `SELECT name, wali_kelas_id FROM kelas WHERE id = ?`, kelasID).Scan(&kelasName, new(sql.NullInt64))
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		var waliID sql.NullInt64
		if err := q.QueryRowContext(context.Background(), `SELECT wali_kelas_id FROM kelas WHERE id = ?`, kelasID).Scan(&waliID); err != nil {
			return err
		}
		isWali := u.TypeStr() == "wali_kelas" && waliID.Valid && waliID.Int64 == u.ID
		isSek := false
		if u.TypeStr() == "sekretaris" {
			if err := q.QueryRowContext(context.Background(),
				`SELECT EXISTS (SELECT 1 FROM kelas_sekretaris WHERE kelas_id = ? AND user_id = ?)`, kelasID, u.ID).Scan(&isSek); err != nil {
				return err
			}
		}
		canAccess = u.TypeStr() == "kesiswaan" || isWali || isSek
		return nil
	})
	if err != nil {
		return err
	}
	if kelasName == "" || !canAccess {
		return fail(c, fiber.StatusNotFound, "kelas not found")
	}

	start := time.Date(tahun, time.Month(bulan), 1, 0, 0, 0, 0, loc)
	end := start.AddDate(0, 1, -1)

	var rows []rekap.StudentRow
	hashParts := []string{}
	if err := s.Store.Read(func(q db.DBTX) error {
		rs, err := q.QueryContext(context.Background(), `SELECT id, fullname FROM siswa WHERE kelas_id = ? ORDER BY fullname, id`, kelasID)
		if err != nil {
			return err
		}
		idx := map[int64]int{}
		for rs.Next() {
			var id int64
			var name string
			if err := rs.Scan(&id, &name); err != nil {
				rs.Close()
				return err
			}
			idx[id] = len(rows)
			rows = append(rows, rekap.StudentRow{Name: name, Days: map[int]string{}})
		}
		rs.Close()
		if err := rs.Err(); err != nil {
			return err
		}

		rs2, err := q.QueryContext(context.Background(), `
			SELECT a.id, a.siswa_id, a.date,
			       CASE WHEN a._status != 'tunggu' THEN a._status
			            WHEN a.wait_expired_at IS NOT NULL AND a.wait_expired_at <= ? THEN 'bolos'
			            ELSE 'tunggu' END
			FROM absensi a JOIN siswa s ON s.id = a.siswa_id
			WHERE s.kelas_id = ? AND a.date >= ? AND a.date <= ?
			ORDER BY a.id`, time.Now().Unix(), kelasID, start.Format("2006-01-02"), end.Format("2006-01-02"))
		if err != nil {
			return err
		}
		type pair struct {
			id     int64
			status string
		}
		var pairs []pair
		for rs2.Next() {
			var aid, sid int64
			var date, status string
			if err := rs2.Scan(&aid, &sid, &date, &status); err != nil {
				rs2.Close()
				return err
			}
			pairs = append(pairs, pair{aid, status})
			if i, ok := idx[sid]; ok {
				if t, err := time.Parse("2006-01-02", date); err == nil {
					rows[i].Days[t.Day()] = status
				}
			}
		}
		rs2.Close()
		if err := rs2.Err(); err != nil {
			return err
		}
		sort.Slice(pairs, func(i, j int) bool { return pairs[i].id < pairs[j].id })
		var sb strings.Builder
		for _, p := range pairs {
			fmt.Fprintf(&sb, "%d:%s;", p.id, p.status)
		}
		hashParts = append(hashParts, sb.String())
		return nil
	}); err != nil {
		return err
	}

	sum := md5.Sum([]byte(strings.Join(hashParts, "")))
	fileID := "rekap-" + hex.EncodeToString(sum[:])

	if s.Files.Exists(fileID) {
		return ok(c, fiber.Map{"file_id": fileID})
	}

	s.pdfMu <- struct{}{}
	pdfBytes, genErr := rekap.Generate(kelasName, bulan, tahun, rows, time.Now().In(loc))
	<-s.pdfMu
	if genErr != nil {
		return genErr
	}

	bulanName, _ := localizeMonth(bulan)
	filename := fmt.Sprintf("Rekap %s-%s%d.pdf", kelasName, bulanName, tahun)
	filename = strings.ReplaceAll(filename, " ", "-")
	if err := s.Files.Put(fileID, filename, "application/pdf", pdfBytes, 24*time.Hour); err != nil {
		return err
	}
	return ok(c, fiber.Map{"file_id": fileID})
}
