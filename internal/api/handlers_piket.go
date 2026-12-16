package api

import (
	"context"
	"database/sql"
	"sort"
	"time"

	"github.com/gofiber/fiber/v2"
)

type piketItem struct {
	Siswa     int64  `json:"siswa"`
	Timestamp int64  `json:"timestamp"`
	Type      string `json:"type"`
}

var dayColumns = [7]string{"sunday", "senin", "selasa", "rabu", "kamis", "jumat", "sabtu"}

func (s *Server) piketUpload(c *fiber.Ctx) error {
	var incoming []piketItem
	if err := c.BodyParser(&incoming); err != nil {
		return fail(c, fiber.StatusBadRequest, "data tidak valid")
	}
	for _, it := range incoming {
		if it.Type != "absen_masuk" && it.Type != "absen_pulang" {
			return fail(c, fiber.StatusBadRequest, "data tidak valid")
		}
	}
	u := currentUser(c)
	loc := s.Cfg.Loc
	host := c.Get("Host")

	err := s.Store.Write(func(tx *sql.Tx) error {
		ctx := context.Background()
		now := time.Now()

		var pending []piketItem
		rows, err := tx.QueryContext(ctx, `SELECT siswa_id, timestamp, type FROM piket_pending WHERE host = ? ORDER BY id`, host)
		if err != nil {
			return err
		}
		for rows.Next() {
			var it piketItem
			if err := rows.Scan(&it.Siswa, &it.Timestamp, &it.Type); err != nil {
				rows.Close()
				return err
			}
			pending = append(pending, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM piket_pending WHERE host = ? AND created_at < ?`,
			host, now.Add(-48*time.Hour).Unix()); err != nil {
			return err
		}

		all := make([]piketItem, 0, len(pending)+len(incoming))
		all = append(all, pending...)
		all = append(all, incoming...)
		sort.SliceStable(all, func(i, j int) bool {
			return priority(all[i].Type) < priority(all[j].Type)
		})

		var invalids []piketItem
		for _, it := range all {
			t := time.Unix(it.Timestamp, 0).In(loc)
			weekday := int(t.Weekday())
			if weekday == 0 {
				continue // Sunday
			}
			dateStr := t.Format("2006-01-02")
			dayCol := dayColumns[weekday]

			var kelasID int64
			err := tx.QueryRowContext(ctx, `SELECT kelas_id FROM siswa WHERE id = ?`, it.Siswa).Scan(&kelasID)
			if err != nil {
				invalids = append(invalids, it)
				continue
			}

			var jamKeluar string
			err = tx.QueryRowContext(ctx, `
				SELECT s.jam_keluar FROM absensi_sessions s
				JOIN absensi_session_kelas sk ON sk.session_id = s.id
				WHERE sk.kelas_id = ? AND s.`+dayCol+` = 1
				ORDER BY s.rowid LIMIT 1`, kelasID).Scan(&jamKeluar)
			if err == sql.ErrNoRows {
				invalids = append(invalids, it)
				continue
			} else if err != nil {
				return err
			}

			var absensiID int64
			err = tx.QueryRowContext(ctx, `SELECT id FROM absensi WHERE siswa_id = ? AND date = ?`, it.Siswa, dateStr).Scan(&absensiID)
			hasAbsensi := err == nil
			if err != nil && err != sql.ErrNoRows {
				return err
			}

			switch it.Type {
			case "absen_pulang":
				if !hasAbsensi {
					invalids = append(invalids, it)
					continue
				}
				if _, err := tx.ExecContext(ctx, `UPDATE absensi SET _status = 'hadir' WHERE id = ?`, absensiID); err != nil {
					return err
				}
			case "absen_masuk":
				if hasAbsensi {
					continue
				}
				jk, perr := time.Parse("15:04:05", jamKeluar)
				if perr != nil {
					jk, perr = time.Parse("15:04", jamKeluar)
					if perr != nil {
						return perr
					}
				}
				localNow := now.In(loc)
				waitExpired := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), jk.Hour(), jk.Minute(), jk.Second(), 0, loc).Unix()
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO absensi (date, siswa_id, created_at, updated_at, wait_expired_at, by_id, _status)
					VALUES (?, ?, ?, ?, ?, ?, 'tunggu')`,
					dateStr, it.Siswa, now.Unix(), now.Unix(), waitExpired, u.ID); err != nil {
					return err
				}
			}
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM piket_pending WHERE host = ?`, host); err != nil {
			return err
		}
		for _, it := range invalids {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO piket_pending (host, siswa_id, timestamp, type, created_at)
				VALUES (?, ?, ?, ?, ?)`, host, it.Siswa, it.Timestamp, it.Type, now.Unix()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return ok(c, fiber.Map{"invalids": []any{}})
}

func priority(t string) int {
	if t == "absen_masuk" {
		return 0
	}
	return 1
}
