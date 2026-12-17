package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/lzstring"
)

type uploadItem struct {
	Action string `json:"action"`
	Data   string `json:"data"`
}

type uploadRequest struct {
	Data []uploadItem `json:"data"`
}

type upPayload struct {
	Date           string  `json:"date"`
	Siswa          int64   `json:"siswa"`
	Kelas          int64   `json:"kelas"`
	Status         string  `json:"status"`
	PreviousStatus *string `json:"previous_status"`
	UpdatedAt      *int64  `json:"updated_at"`
}

type upSiswa struct {
	id          int64
	name        string
	kelasID     int64
	kelasName   string
	waliKelasID sql.NullInt64
}

type absensiRow struct {
	id        int64
	date      string
	siswaID   int64
	status    string
	byID      sql.NullInt64
	byName    string
	updatedAt int64
	siswaName string
	kelasID   int64
}

type httpErr struct {
	status int
	detail string
}

func (e *httpErr) Error() string { return e.detail }

var validStatuses = map[string]bool{
	"hadir": true, "sakit": true, "izin": true, "alfa": true, "bolos": true, "tunggu": true,
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func anySlice[T any](in []T) []any {
	out := make([]any, len(in))
	for i, v := range in {
		out[i] = v
	}
	return out
}

func (s *Server) upload(c *fiber.Ctx) error {
	var req uploadRequest
	if err := c.BodyParser(&req); err != nil {
		return fail(c, fiber.StatusBadRequest, "data tidak valid")
	}
	return s.processUpload(c, req.Data)
}

func (s *Server) compressedUpload(c *fiber.Ctx) error {
	var body struct {
		Data string `json:"data"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "data tidak valid")
	}
	raw, err := lzstring.DecompressFromBase64(body.Data)
	if err != nil {
		return fail(c, fiber.StatusBadRequest, "data tidak valid")
	}
	var items []uploadItem
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return fail(c, fiber.StatusBadRequest, "data tidak valid")
	}
	return s.processUpload(c, items)
}

type actionKind int

const (
	actionUnlock actionKind = 0
	actionAbsen  actionKind = 1
	actionLock   actionKind = 2
)

type parsedAction struct {
	action  string
	date    time.Time
	payload upPayload
	siswa   *upSiswa
}

func (s *Server) processUpload(c *fiber.Ctx, items []uploadItem) error {
	u := currentUser(c)
	loc := s.Cfg.Loc

	sorted := make([]uploadItem, len(items))
	copy(sorted, items)
	kind := func(a string) int {
		switch a {
		case "unlock":
			return int(actionUnlock)
		case "absen":
			return int(actionAbsen)
		default:
			return int(actionLock)
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool { return kind(sorted[i].Action) < kind(sorted[j].Action) })

	var conflicts []fiber.Map
	conflicts = []fiber.Map{}

	err := s.Store.Write(func(tx *sql.Tx) error {
		ctx := context.Background()
		var actions []parsedAction
		siswaIDs := map[int64]bool{}
		kelasIDs := map[int64]bool{}

		for _, it := range sorted {
			var p upPayload
			if err := json.Unmarshal([]byte(it.Data), &p); err != nil {
				continue
			}
			date, err := parseDateLoose(p.Date, loc)
			if err != nil {
				continue
			}
			actions = append(actions, parsedAction{action: it.Action, date: date, payload: p})
			if it.Action == "absen" {
				siswaIDs[p.Siswa] = true
			}
			if it.Action == "lock" || it.Action == "unlock" {
				kelasIDs[p.Kelas] = true
			}
		}

		// Preload siswa + kelas
		siswas := map[int64]*upSiswa{}
		if len(siswaIDs) > 0 {
			ids := make([]int64, 0, len(siswaIDs))
			for id := range siswaIDs {
				ids = append(ids, id)
			}
			rows, err := tx.QueryContext(ctx, `
				SELECT s.id, s.fullname, s.kelas_id, k.name, k.wali_kelas_id
				FROM siswa s JOIN kelas k ON k.id = s.kelas_id
				WHERE s.id IN (`+placeholders(len(ids))+`)`, anySlice(ids)...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var sw upSiswa
				if err := rows.Scan(&sw.id, &sw.name, &sw.kelasID, &sw.kelasName, &sw.waliKelasID); err != nil {
					rows.Close()
					return err
				}
				siswas[sw.id] = &sw
				kelasIDs[sw.kelasID] = true
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}

		// Resolve siswa pointers
		for i := range actions {
			if actions[i].action == "absen" {
				actions[i].siswa = siswas[actions[i].payload.Siswa]
			}
			if s := actions[i].siswa; s != nil {
				kelasIDs[s.kelasID] = true
			}
		}

		// sekretaris per kelas
		sekretaris := map[int64]map[int64]bool{}
		if len(kelasIDs) > 0 {
			ids := make([]int64, 0, len(kelasIDs))
			for id := range kelasIDs {
				ids = append(ids, id)
			}
			rows, err := tx.QueryContext(ctx, `SELECT kelas_id, user_id FROM kelas_sekretaris WHERE kelas_id IN (`+placeholders(len(ids))+`)`, anySlice(ids)...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var kid, uid int64
				if err := rows.Scan(&kid, &uid); err != nil {
					rows.Close()
					return err
				}
				if sekretaris[kid] == nil {
					sekretaris[kid] = map[int64]bool{}
				}
				sekretaris[kid][uid] = true
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}

		// locks
		locks := map[string]bool{}
		if len(kelasIDs) > 0 {
			ids := make([]int64, 0, len(kelasIDs))
			for id := range kelasIDs {
				ids = append(ids, id)
			}
			rows, err := tx.QueryContext(ctx, `SELECT kelas_id, date, locked FROM kunci_absensi WHERE kelas_id IN (`+placeholders(len(ids))+`)`, anySlice(ids)...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var kid int64
				var date string
				var locked bool
				if err := rows.Scan(&kid, &date, &locked); err != nil {
					rows.Close()
					return err
				}
				locks[date+"_"+fmt.Sprint(kid)] = locked
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}

		// existing absensi
		absByKey := map[string]*absensiRow{}
		if len(siswaIDs) > 0 {
			ids := make([]int64, 0, len(siswaIDs))
			for id := range siswaIDs {
				ids = append(ids, id)
			}
			now := time.Now().Unix()
			today := time.Now().In(loc).Format("2006-01-02")
			args := append([]any{now}, anySlice(ids)...)
			args = append(args, today)
			rows, err := tx.QueryContext(ctx, `
				SELECT a.id, a.date, a.siswa_id,
				       CASE WHEN a._status != 'tunggu' THEN a._status
				            WHEN a.wait_expired_at IS NOT NULL AND a.wait_expired_at <= ? THEN 'bolos'
				            ELSE 'tunggu' END,
				       a.by_id,
				       COALESCE(NULLIF(u.full_name, ''), u.username, ''),
				       a.updated_at, s.fullname, s.kelas_id
				FROM absensi a
				JOIN siswa s ON s.id = a.siswa_id
				LEFT JOIN users u ON u.id = a.by_id
				WHERE a.siswa_id IN (`+placeholders(len(ids))+`) AND a.date <= ?`, args...)
			if err != nil {
				return err
			}
			for rows.Next() {
				var a absensiRow
				var date string
				if err := rows.Scan(&a.id, &date, &a.siswaID, &a.status, &a.byID, &a.byName, &a.updatedAt, &a.siswaName, &a.kelasID); err != nil {
					rows.Close()
					return err
				}
				a.date = date
				absByKey[date+"_"+fmt.Sprint(a.siswaID)] = &a
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}

		type newAbs struct {
			siswaID   int64
			date      string
			status    string
			createdAt int64
			updatedAt int64
			byID      int64
		}
		var newList []newAbs
		newKeys := map[string]bool{}
		updated := map[int64]*absensiRow{}

		for _, act := range actions {
			p := act.payload
			dateStr := act.date.Format("2006-01-02")

			if act.action == "absen" {
				sw := act.siswa
				if sw == nil {
					continue
				}
				seks := sekretaris[sw.kelasID]
				canAccess := (sw.waliKelasID.Valid && sw.waliKelasID.Int64 == u.ID) || (seks != nil && seks[u.ID])
				if !canAccess {
					continue
				}
				if locks[dateStr+"_"+fmt.Sprint(sw.kelasID)] {
					return &httpErr{status: fiber.StatusForbidden, detail: fmt.Sprintf(
						"Tidak bisa melanjutkan aksi. Absen tanggal %s sedang dikunci, coba hubungi wali kelas atau operator", dateStr)}
				}
				updatedAt := time.Now().In(loc)
				if p.UpdatedAt != nil {
					updatedAt = time.Unix(*p.UpdatedAt, 0).In(loc)
				}
				if !validStatuses[p.Status] {
					continue
				}

				key := dateStr + "_" + fmt.Sprint(sw.id)
				if existing, ok := absByKey[key]; ok {
					if !existing.byID.Valid {
						existing.status = p.Status
						existing.updatedAt = updatedAt.Unix()
						existing.byID = sql.NullInt64{Int64: u.ID, Valid: true}
						existing.byName = u.DisplayName()
						updated[existing.id] = existing
						continue
					}
					cur := existing.status
					newStatus := p.Status
					if cur == newStatus {
						continue
					}
					if existing.byID.Int64 == u.ID {
						existing.status = newStatus
						existing.updatedAt = updatedAt.Unix()
						updated[existing.id] = existing
						continue
					}
					var prev string
					hasPrev := false
					if p.PreviousStatus != nil && *p.PreviousStatus != "" {
						prev = *p.PreviousStatus
						hasPrev = true
					}
					if !hasPrev {
						conflicts = append(conflicts, conflictMap(existing, u, newStatus))
						continue
					}
					if prev == cur || cur == "tunggu" {
						existing.status = newStatus
						existing.updatedAt = updatedAt.Unix()
						existing.byID = sql.NullInt64{Int64: u.ID, Valid: true}
						existing.byName = u.DisplayName()
						updated[existing.id] = existing
					} else {
						conflicts = append(conflicts, conflictMap(existing, u, newStatus))
					}
				} else {
					if !newKeys[key] {
						newKeys[key] = true
						newList = append(newList, newAbs{
							siswaID:   sw.id,
							date:      dateStr,
							status:    p.Status,
							createdAt: updatedAt.Unix(),
							updatedAt: updatedAt.Unix(),
							byID:      u.ID,
						})
					}
				}
			} else if act.action == "lock" || act.action == "unlock" {
				if u.TypeStr() != "wali_kelas" {
					return &httpErr{status: fiber.StatusForbidden, detail: "Ditolak"}
				}
				kelasID := p.Kelas
				var wali sql.NullInt64
				if err := tx.QueryRowContext(ctx, `SELECT wali_kelas_id FROM kelas WHERE id = ?`, kelasID).Scan(&wali); err != nil {
					if err == sql.ErrNoRows {
						return &httpErr{status: fiber.StatusForbidden, detail: "Ditolak"}
					}
					return err
				}
				seks := sekretaris[kelasID]
				owns := (wali.Valid && wali.Int64 == u.ID) || (seks != nil && seks[u.ID]) || u.TypeStr() == "kesiswaan"
				if !owns {
					return &httpErr{status: fiber.StatusForbidden, detail: "Ditolak"}
				}
				locked := act.action == "lock"
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO kunci_absensi (date, kelas_id, locked) VALUES (?, ?, ?)
					ON CONFLICT(kelas_id, date) DO UPDATE SET locked = excluded.locked`,
					dateStr, kelasID, locked); err != nil {
					return err
				}
				locks[dateStr+"_"+fmt.Sprint(kelasID)] = locked
			}
		}

		for _, n := range newList {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO absensi (date, siswa_id, created_at, updated_at, by_id, _status)
				VALUES (?, ?, ?, ?, ?, ?)`, n.date, n.siswaID, n.createdAt, n.updatedAt, n.byID, n.status); err != nil {
				return err
			}
		}
		for _, a := range updated {
			if _, err := tx.ExecContext(ctx, `
				UPDATE absensi SET _status = ?, updated_at = ?, by_id = ? WHERE id = ?`,
				a.status, a.updatedAt, a.byID, a.id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		var he *httpErr
		if asHTTPErr(err, &he) {
			return fail(c, he.status, he.detail)
		}
		return err
	}
	return ok(c, fiber.Map{"conflicts": conflicts})
}

func asHTTPErr(err error, target **httpErr) bool {
	if e, ok := err.(*httpErr); ok {
		*target = e
		return true
	}
	return false
}

func conflictMap(a *absensiRow, u *User, newStatus string) fiber.Map {
	return fiber.Map{
		"type":             "absensi",
		"absensi_id":       a.id,
		"absensi_siswa":    a.siswaName,
		"absensi_siswa_id": a.siswaID,
		"absensi_kelas_id": a.kelasID,
		"absensi_date":     a.date,
		"other": fiber.Map{
			"display_name":   a.byName,
			"absensi_status": a.status,
		},
		"self": fiber.Map{
			"display_name":   u.DisplayName(),
			"absensi_status": newStatus,
		},
	}
}
