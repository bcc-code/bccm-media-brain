package mount

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLocalPath(t *testing.T) {
	for _, c := range []struct {
		base, rel, want string
	}{
		{"file:///mnt/VX-42/", "raw/a_lowres_wm.mp4", "/mnt/VX-42/raw/a_lowres_wm.mp4"},
		{"file:///mnt/VX-42", "a.mp4", "/mnt/VX-42/a.mp4"},
		{"file://localhost/mnt/x/", "a b.mp4", "/mnt/x/a b.mp4"},
		{"file:///mnt/a%20b/", "c.mp4", "/mnt/a b/c.mp4"},
		{"file:///mnt/VX-42/", "../other/a.mp4", ""},
		{"file:///mnt/VX-42/", "raw/../../a.mp4", ""},
		{"file:///mnt/VX-42/", "", ""},
		{"file://nas.example/mnt/x/", "a.mp4", ""},
		{"s3://bucket/", "a.mp4", ""},
		{"file:", "a.mp4", ""},
		{"::", "a.mp4", ""},
	} {
		got, ok := LocalPath(c.base, c.rel)
		if ok != (c.want != "") || got != filepath.FromSlash(c.want) {
			t.Errorf("LocalPath(%q, %q) = %q %v, want %q", c.base, c.rel, got, ok, c.want)
		}
	}
}

func TestOpenRefusesWhatIsNotAFile(t *testing.T) {
	if _, err := Open(t.TempDir()); err == nil {
		t.Fatal("a directory was opened")
	}
	if _, err := Open(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("a missing file was opened")
	}
	path := filepath.Join(t.TempDir(), "a.mp4")
	if err := os.WriteFile(path, []byte("xyz"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := Open(path)
	if err != nil || f.ModTime.After(time.Now()) || f.Size != 3 || f.Name != "a.mp4" {
		t.Fatalf("Open = %+v, %v", f, err)
	}
	_ = f.Close()
}
