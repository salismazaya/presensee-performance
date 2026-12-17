package admin

import (
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/xuri/excelize/v2"

	"github.com/salismazaya/presensee-performance/internal/db"
)

func (s *Server) registerExtras(g fiber.Router) {
	g.Get("/naik-kelas/", s.naikForm)
	g.Post("/naik-kelas/", s.naikPost)
	g.Get("/import-siswa/", s.importForm)
	g.Post("/import-siswa/", s.importPost)
	g.Get("/export-absensi/", s.exportForm)
	g.Post("/export-absensi/", s.exportPost)
}

func (s *Server) activeKelasOptions(selected int64) []Option {
	opts := []Option{{Value: "", Label: "— pilih —"}}
	_ = s.Store.Read(func(q db.DBTX) error {
		rs, err := q.QueryContext(cronCtx(), `SELECT id, name FROM kelas WHERE active = 1 ORDER BY name`)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var kid int64
			var name string
			rs.Scan(&kid, &name)
			opts = append(opts, Option{Value: strconv.FormatInt(kid, 10), Label: name, Selected: kid == selected})
		}
		return nil
	})
	return opts
}

func (s *Server) naikForm(c *fiber.Ctx) error {
	return s.render(c, "naik", "Naik Kelas", "naikkelas", fiber.Map{
		"Kelas": s.activeKelasOptions(0),
		"CSRF":  s.ensureCSRF(c),
	})
}

func (s *Server) naikPost(c *fiber.Ctx) error {
	var oldKelasID int64
	var newName string
	isJSON := strings.Contains(c.Get("Content-Type"), "application/json")
	if isJSON {
		var body struct {
			OldKelasID   int64  `json:"old_kelas_id"`
			NewKelasName string `json:"new_kelas_name"`
		}
		if err := c.BodyParser(&body); err != nil {
			return c.SendString("NOT_OK")
		}
		oldKelasID = body.OldKelasID
		newName = strings.TrimSpace(body.NewKelasName)
	} else {
		oldKelasID = parseFormInt64(c.FormValue("old_kelas_id"))
		newName = strings.TrimSpace(c.FormValue("new_kelas_name"))
	}
	if oldKelasID == 0 || newName == "" {
		if isJSON {
			return c.SendString("NOT_OK")
		}
		return s.redirectMsg(c, "/admin/naik-kelas/", "", "Kelas lama dan nama kelas baru wajib diisi")
	}

	var newID int64
	err := s.Store.Write(func(tx *sql.Tx) error {
		var oldName string
		if err := tx.QueryRow(`SELECT name FROM kelas WHERE id = ?`, oldKelasID).Scan(&oldName); err != nil {
			return err
		}
		res, err := tx.Exec(`INSERT INTO kelas (name, active) VALUES (?, 1)`, newName)
		if err != nil {
			return err
		}
		newID, _ = res.LastInsertId()
		if _, err := tx.Exec(`UPDATE kelas SET active = 0 WHERE id = ?`, oldKelasID); err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE siswa SET kelas_id = ? WHERE kelas_id = ?`, newID, oldKelasID)
		return err
	})
	if err != nil {
		if isJSON {
			return c.SendString("NOT_OK")
		}
		msg := "Gagal naik kelas: " + err.Error()
		if isUniqueErr(err) {
			msg = "Nama kelas baru sudah dipakai"
		}
		return s.redirectMsg(c, "/admin/naik-kelas/", "", msg)
	}
	if isJSON {
		return c.SendString(strconv.FormatInt(newID, 10))
	}
	return s.redirectMsg(c, "/admin/naik-kelas/", fmt.Sprintf("Sukses memindahkan seluruh siswa ke kelas baru (ID %d)", newID), "")
}

func (s *Server) importForm(c *fiber.Ctx) error {
	return s.render(c, "import", "Import Siswa", "import", fiber.Map{
		"CSRF": s.ensureCSRF(c),
	})
}

func (s *Server) importPost(c *fiber.Ctx) error {
	fh, err := c.FormFile("excel_file")
	if err != nil || fh == nil {
		return s.redirectMsg(c, "/admin/import-siswa/", "", "File wajib dipilih")
	}
	if !strings.HasSuffix(strings.ToLower(fh.Filename), ".xlsx") {
		return s.redirectMsg(c, "/admin/import-siswa/", "", "Format file harus .xlsx")
	}
	src, err := fh.Open()
	if err != nil {
		return s.redirectMsg(c, "/admin/import-siswa/", "", "Gagal membuka file")
	}
	defer src.Close()
	data, err := io.ReadAll(src)
	if err != nil {
		return s.redirectMsg(c, "/admin/import-siswa/", "", "Gagal membaca file")
	}
	wb, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return s.redirectMsg(c, "/admin/import-siswa/", "", "File Excel tidak valid: "+err.Error())
	}
	defer wb.Close()
	sheets := wb.GetSheetList()
	if len(sheets) == 0 {
		return s.redirectMsg(c, "/admin/import-siswa/", "", "Sheet tidak ditemukan")
	}
	rows, err := wb.GetRows(sheets[0])
	if err != nil {
		return s.redirectMsg(c, "/admin/import-siswa/", "", "Gagal membaca baris")
	}

	success, skipped := 0, 0
	err = s.Store.Write(func(tx *sql.Tx) error {
		for i, row := range rows {
			if i == 0 {
				continue
			}
			get := func(idx int) string {
				if idx < len(row) {
					return strings.TrimSpace(row[idx])
				}
				return ""
			}
			nama := get(0)
			kelasName := get(1)
			nis := get(2)
			nisn := get(3)
			if nama == "" || kelasName == "" {
				continue
			}
			if nis != "" {
				var n int
				if err := tx.QueryRow(`SELECT COUNT(*) FROM siswa WHERE nis = ?`, nis).Scan(&n); err != nil {
					return err
				}
				if n > 0 {
					skipped++
					continue
				}
			}
			if nisn != "" {
				var n int
				if err := tx.QueryRow(`SELECT COUNT(*) FROM siswa WHERE nisn = ?`, nisn).Scan(&n); err != nil {
					return err
				}
				if n > 0 {
					skipped++
					continue
				}
			}
			var kelasID int64
			err := tx.QueryRow(`SELECT id FROM kelas WHERE name = ?`, kelasName).Scan(&kelasID)
			if err == sql.ErrNoRows {
				res, err := tx.Exec(`INSERT INTO kelas (name, active) VALUES (?, 1)`, kelasName)
				if err != nil {
					return err
				}
				kelasID, _ = res.LastInsertId()
			} else if err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO siswa (fullname, kelas_id, nis, nisn) VALUES (?, ?, ?, ?)`,
				nama, kelasID, nullIfEmpty(nis), nullIfEmpty(nisn)); err != nil {
				return err
			}
			success++
		}
		return nil
	})
	if err != nil {
		return s.redirectMsg(c, "/admin/import-siswa/", "", "Terjadi kesalahan saat memproses file: "+err.Error())
	}
	return s.redirectMsg(c, "/admin/import-siswa/",
		fmt.Sprintf("Import Selesai! Berhasil: %d, Skipped (Duplikat): %d", success, skipped), "")
}

func (s *Server) exportForm(c *fiber.Ctx) error {
	kelasOpts := s.activeKelasOptions(0)
	var months, years []Option
	for m := 1; m <= 12; m++ {
		months = append(months, Option{Value: strconv.Itoa(m), Label: strconv.Itoa(m)})
	}
	nowYear := time.Now().Year()
	for y := 2020; y <= nowYear+1; y++ {
		years = append(years, Option{Value: strconv.Itoa(y), Label: strconv.Itoa(y)})
	}
	return s.render(c, "export", "Export Absensi", "export", fiber.Map{
		"Kelas":  kelasOpts,
		"Months": months,
		"Years":  years,
		"CSRF":   s.ensureCSRF(c),
	})
}

func (s *Server) exportPost(c *fiber.Ctx) error {
	kelasID := parseFormInt64(c.FormValue("kelas"))
	month := int(parseFormInt64(c.FormValue("month")))
	year := int(parseFormInt64(c.FormValue("year")))
	if month < 1 || month > 12 || year < 2000 {
		return c.Status(fiber.StatusBadRequest).SendString("Periode tidak valid")
	}
	var kelasName string
	err := s.Store.Read(func(q db.DBTX) error {
		return q.QueryRowContext(cronCtx(), `SELECT name FROM kelas WHERE id = ?`, kelasID).Scan(&kelasName)
	})
	if err != nil {
		return c.Status(fiber.StatusNotFound).SendString("Kelas tidak ditemukan")
	}

	daysInMonth := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, s.Cfg.Loc).Day()
	type siswaRow struct {
		id       int64
		nis      string
		fullname string
	}
	type statusCell struct {
		status string
		day    int
	}
	var siswas []siswaRow
	absMap := map[string]string{}

	err = s.Store.Read(func(q db.DBTX) error {
		rs, err := q.QueryContext(cronCtx(), `SELECT id, COALESCE(nis, ''), fullname FROM siswa WHERE kelas_id = ? ORDER BY fullname`, kelasID)
		if err != nil {
			return err
		}
		for rs.Next() {
			var sr siswaRow
			if err := rs.Scan(&sr.id, &sr.nis, &sr.fullname); err != nil {
				rs.Close()
				return err
			}
			siswas = append(siswas, sr)
		}
		rs.Close()
		rs2, err := q.QueryContext(cronCtx(), `
			SELECT a.siswa_id, substr(a.date, 9, 2),
			       CASE WHEN a._status != 'tunggu' THEN a._status
			            WHEN a.wait_expired_at IS NOT NULL AND a.wait_expired_at <= ? THEN 'bolos'
			            ELSE 'tunggu' END
			FROM absensi a JOIN siswa s ON s.id = a.siswa_id
			WHERE s.kelas_id = ? AND substr(a.date, 1, 7) = ?`, time.Now().Unix(), kelasID, fmt.Sprintf("%04d-%02d", year, month))
		if err != nil {
			return err
		}
		defer rs2.Close()
		for rs2.Next() {
			var sid int64
			var day, status string
			if err := rs2.Scan(&sid, &day, &status); err != nil {
				return err
			}
			absMap[fmt.Sprintf("%d_%s", sid, day)] = status
		}
		return rs2.Err()
	})
	if err != nil {
		return err
	}

	f := excelize.NewFile()
	sheet := "Rekap Absensi"
	f.SetSheetName("Sheet1", sheet)
	lastCol := 3 + daysInMonth + 5
	lastColLetter, _ := excelize.ColumnNumberToName(lastCol)
	f.MergeCell(sheet, "A1", fmt.Sprintf("%s1", lastColLetter))
	f.SetCellValue(sheet, "A1", fmt.Sprintf("LAPORAN ABSENSI KELAS %s - PERIODE %d/%d", kelasName, month, year))
	titleStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Size: 14, Bold: true}, Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"}})
	f.SetCellStyle(sheet, "A1", "A1", titleStyle)

	headers := []string{"No", "NIS", "Nama Siswa"}
	for d := 1; d <= daysInMonth; d++ {
		headers = append(headers, strconv.Itoa(d))
	}
	headers = append(headers, "H", "S", "I", "A", "B")
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"4F81BD"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 2)
		f.SetCellValue(sheet, cell, h)
		f.SetCellStyle(sheet, cell, cell, headerStyle)
		colName, _ := excelize.ColumnNumberToName(i + 1)
		width := 5.0
		if i == 1 {
			width = 15
		} else if i == 2 {
			width = 30
		}
		f.SetColWidth(sheet, colName, colName, width)
	}

	for i, sr := range siswas {
		rowNum := i + 3
		f.SetCellValue(sheet, fmt.Sprintf("A%d", rowNum), i+1)
		f.SetCellValue(sheet, fmt.Sprintf("B%d", rowNum), sr.nis)
		f.SetCellValue(sheet, fmt.Sprintf("C%d", rowNum), sr.fullname)
		counts := map[string]int{}
		for d := 1; d <= daysInMonth; d++ {
			col, _ := excelize.CoordinatesToCellName(3+d, rowNum)
			st := absMap[fmt.Sprintf("%d_%02d", sr.id, d)]
			if st == "" {
				f.SetCellValue(sheet, col, "-")
				continue
			}
			letter := strings.ToUpper(st[:1])
			f.SetCellValue(sheet, col, letter)
			counts[st]++
		}
		summaryStart := 4 + daysInMonth
		for j, st := range []string{"hadir", "sakit", "izin", "alfa", "bolos"} {
			col, _ := excelize.CoordinatesToCellName(summaryStart+j, rowNum)
			f.SetCellValue(sheet, col, counts[st])
		}
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return err
	}
	filename := fmt.Sprintf("Absensi_%s_%d_%d.xlsx", kelasName, year, month)
	c.Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Set("Content-Disposition", "attachment; filename="+filename)
	return c.Send(buf.Bytes())
}
