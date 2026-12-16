package lzstring

import "testing"

const (
	vectorInput    = "NobwRAhgxgLglgewHZgFyQEYGcCmKA0YAJhDBGmCADphZxYDuENqAjPjSTDizQEysAtAAYAzIL4A2Gh1pkYAVyy8wACwhE4AJxoBfMLoC6QA"
	vectorExpected = `[{"action":"absen","data":"{\"siswa\":1,\"date\":\"21-03-26\",\"status\":\"hadir\"}"}]`
)

func TestDecompressFromBase64(t *testing.T) {
	got, err := DecompressFromBase64(vectorInput)
	if err != nil {
		t.Fatal(err)
	}
	if got != vectorExpected {
		t.Fatalf("got %q want %q", got, vectorExpected)
	}
}

func TestDecompressInvalid(t *testing.T) {
	if _, err := DecompressFromBase64(""); err == nil {
		t.Fatal("expected error on empty")
	}
	if out, err := DecompressFromBase64("!!!not-lz"); err == nil && out != "" {
		t.Logf("weird but no panic: %q", out)
	}
}
