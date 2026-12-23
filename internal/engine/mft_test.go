//go:build linux

package engine

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// A real NTFS drive in a file, filled through ntfs-3g, must give the same totals as walking through it.
func TestMFT(t *testing.T) {
	if _, err := exec.LookPath("mkntfs"); err != nil {
		t.Skip("no NTFS tools")
	}
	dir := t.TempDir()
	img, mnt := filepath.Join(dir, "disk.img"), filepath.Join(dir, "mnt")
	run := func(name string, args ...string) error {
		out, err := exec.Command(name, args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%s: %v %s", name, err, out)
		}
		return nil
	}
	f, err := os.Create(img)
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Truncate(300 << 20)
	f.Close()
	if err := run("mkntfs", "-F", "-Q", "-q", img); err != nil {
		t.Skip(err)
	}
	_ = os.Mkdir(mnt, 0o755)
	if err := run("ntfs-3g", "-o", "compression", img, mnt); err != nil {
		t.Skip(err)
	}
	mounted := true
	end := func() {
		if mounted {
			_ = run("sync")
			for i := 0; i < 20; i++ {
				if run("umount", mnt) == nil {
					break
				}
				time.Sleep(200 * time.Millisecond)
			}
			mounted = false
		}
	}
	defer end()
	files := 0
	for i := 0; i < 9000; i++ { // enough records to break the table into pieces
		p := filepath.Join(mnt, fmt.Sprintf("Folder %d", i%17), fmt.Sprintf("زیر %d", i%41), fmt.Sprintf("a rather long file name number %05d.dat", i))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, make([]byte, (i*37)%9000), 0o644); err != nil {
			t.Fatal(err)
		}
		files++
		if i%9 == 0 {
			_ = os.WriteFile(filepath.Join(mnt, fmt.Sprintf("filler%d", i)), make([]byte, 20000), 0o644)
			files++
		}
		if i%11 == 0 {
			_ = os.Remove(filepath.Join(mnt, fmt.Sprintf("filler%d", i-9*(i%2))))
		}
	}
	big := filepath.Join(mnt, "big.bin")
	if err := os.WriteFile(big, make([]byte, 40<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	// a hole: large on paper, small on the drive
	if h, err := os.Create(filepath.Join(mnt, "Folder 1", "hole.bin")); err == nil {
		_, _ = h.WriteAt([]byte("end"), 60<<20)
		h.Close()
	}
	// one file in two places
	_ = os.Link(big, filepath.Join(mnt, "Folder 2", "same.bin"))
	// many names make a description that needs a second record
	many := filepath.Join(mnt, "Folder 3", "many.bin")
	_ = os.WriteFile(many, make([]byte, 123456), 0o644)
	for i := 0; i < 30; i++ {
		_ = os.Link(many, filepath.Join(mnt, "Folder 3", fmt.Sprintf("another long name for the very same file %d.bin", i)))
	}

	type sum struct{ bytes, count int64 }
	want := map[string]*sum{}
	seen := map[uint64]bool{}
	walkDirs(context.Background(), []string{mnt}, 1, func(d string, list []entry, err error) []string {
		if err != nil {
			t.Fatal(err)
		}
		s := &sum{}
		want[d] = s
		var more []string
		for _, x := range list {
			if x.dir {
				more = append(more, x.path)
				continue
			}
			s.count++
			if !seen[x.id] {
				seen[x.id] = true
				s.bytes += x.size
			}
		}
		return more
	})
	end()

	r, err := os.Open(img)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	v, err := openMFT(r)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("table: %d bytes in %d pieces, %d folders, %d files", v.size, len(v.runs), len(want), files)
	dirs, err := v.folders(context.Background(), func(a, b int64) {})
	if err != nil {
		t.Fatal(err)
	}
	tr := treeOf(mnt, dirs)
	if len(tr.dirs) < len(want) {
		t.Errorf("%d folders, want %d", len(tr.dirs), len(want))
	}
	bad := 0
	for p, w := range want {
		if p == mnt {
			continue // hard links and the hole are looked at below
		}
		d := tr.dirs[p]
		if d == nil {
			t.Errorf("%s is missing", p)
			bad++
			continue
		}
		if filepath.Dir(p) == mnt {
			continue
		}
		if d.bytes != w.bytes || d.count != w.count {
			t.Errorf("%s: %d bytes in %d files, want %d in %d", p, d.bytes, d.count, w.bytes, w.count)
			if bad++; bad > 5 {
				break
			}
		}
	}
	root := tr.dirs[mnt]
	var all int64
	for _, w := range want {
		all += w.bytes
	}
	hole := int64(60<<20 + 3)
	if root == nil || root.bytes < all-hole || root.bytes > all-hole+200000 {
		t.Errorf("root %+v, walked %d in %d", root, all-hole, files)
	}
	if d := tr.dirs[filepath.Join(mnt, "Folder 3")]; d == nil || d.bytes < 123456 {
		t.Errorf("the file with many names was lost: %+v", d)
	}
}
