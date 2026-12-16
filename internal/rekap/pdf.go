package rekap

import (
	"bytes"
	"fmt"
	"time"

	"github.com/go-pdf/fpdf"
)

type StudentRow struct {
	Name string
	Days map[int]string // day of month -> status
}

var monthNames = []string{
	"Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

func statusSymbol(s string) string {
	switch s {
	case "hadir":
		return "."
	case "sakit":
		return "S"
	case "izin":
		return "I"
	case "alfa":
		return "A"
	case "bolos":
		return "B"
	default:
		return ""
	}
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) > max {
		return string(r[:max])
	}
	return string(r)
}

// Generate builds the monthly attendance recap PDF (A4 landscape, 31 date columns).
func Generate(kelasName string, bulan, tahun int, rows []StudentRow, now time.Time) ([]byte, error) {
	pdf := fpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(5, 5, 5)
	pdf.SetAutoPageBreak(true, 5)

	const (
		colNo   = 8.0
		colName = 45.0
		colTot  = 7.0
		colDay  = 6.2
		rowH    = 5.2
	)

	bulanName := ""
	if bulan >= 1 && bulan <= 12 {
		bulanName = monthNames[bulan-1]
	}

	drawHeader := func() {
		pdf.SetFont("Helvetica", "B", 13)
		pdf.CellFormat(0, 7, "REKAP ABSENSI BULANAN", "", 1, "C", false, 0, "")
		pdf.SetFont("Helvetica", "", 8)
		pdf.CellFormat(0, 4, fmt.Sprintf("Bulan: %s %d", bulanName, tahun), "", 1, "L", false, 0, "")
		pdf.CellFormat(0, 4, "Kelas: "+kelasName, "", 1, "L", false, 0, "")
		pdf.CellFormat(0, 4, "Tanggal Dibuat: "+now.Format("02/01/2006 15:04"), "", 1, "L", false, 0, "")
		pdf.Ln(1)

		pdf.SetFont("Helvetica", "B", 7)
		pdf.SetFillColor(230, 236, 245)
		pdf.CellFormat(colNo, rowH, "No", "1", 0, "C", true, 0, "")
		pdf.CellFormat(colName, rowH, "Nama", "1", 0, "C", true, 0, "")
		for _, h := range []string{"A", "S", "I", "B"} {
			pdf.CellFormat(colTot, rowH, h, "1", 0, "C", true, 0, "")
		}
		for d := 1; d <= 31; d++ {
			pdf.CellFormat(colDay, rowH, fmt.Sprintf("%d", d), "1", 0, "C", true, 0, "")
		}
		pdf.Ln(-1)
		pdf.SetFont("Helvetica", "", 7)
	}

	pdf.AddPage()
	drawHeader()

	for i, row := range rows {
		if pdf.GetY() > 195 {
			pdf.AddPage()
			drawHeader()
		}
		fill := i%2 == 0
		if fill {
			pdf.SetFillColor(240, 248, 255)
		} else {
			pdf.SetFillColor(255, 255, 255)
		}

		pdf.CellFormat(colNo, rowH, fmt.Sprintf("%d", i+1), "1", 0, "C", fill, 0, "")
		pdf.CellFormat(colName, rowH, truncate(fmt.Sprintf("%s", upper(row.Name)), 30), "1", 0, "L", fill, 0, "")

		counts := map[string]int{}
		for _, s := range row.Days {
			counts[s]++
		}
		for _, st := range []string{"alfa", "sakit", "izin", "bolos"} {
			pdf.CellFormat(colTot, rowH, fmt.Sprintf("%d", counts[st]), "1", 0, "C", fill, 0, "")
		}
		for d := 1; d <= 31; d++ {
			pdf.CellFormat(colDay, rowH, statusSymbol(row.Days[d]), "1", 0, "C", fill, 0, "")
		}
		pdf.Ln(-1)
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func upper(s string) string {
	out := []rune(s)
	for i, r := range out {
		if r >= 'a' && r <= 'z' {
			out[i] = r - 32
		}
	}
	return string(out)
}
