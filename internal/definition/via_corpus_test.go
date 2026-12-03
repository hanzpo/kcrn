package definition

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVIACorpus(t *testing.T) {
	dir := os.Getenv("KCRN_VIA_KEYBOARDS")
	if dir == "" {
		t.Skip("KCRN_VIA_KEYBOARDS not set")
	}
	var n, bad int
	filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || filepath.Ext(p) != ".json" || filepath.Base(p) == "info.json" || filepath.Base(p) == "keyboard.json" {
			return nil
		}
		n++
		d, err := LoadFile(p)
		if err != nil {
			bad++
			t.Errorf("%s: %v", p, err)
			return nil
		}
		if len(d.Layout.Keys) == 0 {
			t.Errorf("%s: no keys", p)
		}
		return nil
	})
	t.Logf("%d files, %d failed", n, bad)
}
