package api

import (
	"testing"
	"time"
)

func TestParseFlexibleDate(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	today := time.Date(2026, 3, 23, 0, 0, 0, 0, loc)
	for _, in := range []string{"21-03-26", "Sen, 21-03-26", "2026-03-21", "21/03/2026"} {
		got, err := ParseDateAt(in, loc, today)
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if got.Format("2006-01-02") != "2026-03-21" {
			t.Fatalf("%q => %v", in, got)
		}
	}
	for _, in := range []string{"32-03-26", "2019-01-01", "2026-12-31", "bukan tanggal"} {
		if _, err := ParseDateAt(in, loc, today); err == nil {
			t.Fatalf("%q should fail", in)
		}
	}
}
