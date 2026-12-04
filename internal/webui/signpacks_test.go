package webui

import (
	"bytes"
	"crypto/sha256"
	"image/png"
	"io/fs"
	"path"
	"testing"
)

func TestEmbeddedSignPacks(t *testing.T) {
	base := SignPackDir("rallycrew")
	if base != "static/signs" || SignPackDir("") != base || SignPackDir("../") != base {
		t.Fatal("old and unknown settings must select the default signs")
	}
	files, err := fs.Glob(Files, base+"/*.png")
	if err != nil || len(files) == 0 {
		t.Fatalf("read base sign list: %v (%d files)", err, len(files))
	}
	for _, file := range files {
		name := path.Base(file)
		seen := make(map[[32]byte]string)
		for _, pack := range []string{"rallycrew", "wrc", "dirt", "rbr"} {
			data, err := Files.ReadFile(path.Join(SignPackDir(pack), name))
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("%s/%s: %v", pack, name, err)
			}
			if b := img.Bounds(); b.Dx() != 256 || b.Dy() != 256 {
				t.Fatalf("%s/%s: unexpected dimensions %s", pack, name, b)
			}
			digest := sha256.Sum256(data)
			if previous := seen[digest]; previous != "" {
				t.Errorf("%s uses the same asset in %s and %s", name, previous, pack)
			}
			seen[digest] = pack
		}
	}
}
