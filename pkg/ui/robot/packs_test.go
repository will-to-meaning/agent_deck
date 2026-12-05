package robot

import (
	"io/fs"
	"testing"
	"testing/fstest"
)

func TestPackSubset(t *testing.T) {
	f := fstest.MapFS{}
	for _, n := range []string{"robot", "entrance", "exit"} {
		p := "magneto/" + n + ".json"
		b, e := fs.ReadFile(bundled, "packs/"+p)
		if e != nil {
			t.Fatal(e)
		}
		f[p] = &fstest.MapFile{Data: b}
	}
	ds := readPacks(f)
	if len(ds) != 1 || ds[0].ID != "magneto" || !ds[0].Entrance.Available() || !ds[0].Exit.Available() {
		t.Fatalf("unexpected pack subset %v", ds)
	}
	delete(f, "magneto/robot.json")
	if len(readPacks(f)) != 0 {
		t.Fatal("removed pack was restored")
	}
}
