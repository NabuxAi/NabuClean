package engine

import (
	"bytes"
	"context"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSqueeze(t *testing.T) {
	p := newPC(t)
	r := newReporter("x", func(Event) {})
	defer r.close()
	ctx := context.Background()
	text := bytes.Repeat([]byte("the same words again and again, as in most programs; "), 40000) // 2 MB
	noise := make([]byte, 2<<20)
	rand.New(rand.NewSource(1)).Read(noise)
	put := func(name string, b []byte) string {
		f := p.put(name, 1)
		if err := os.WriteFile(f, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return f
	}
	exe := put("Games/Racer/racer.exe", text)
	put("Games/Racer/data/one.dat", text)
	put("Games/Racer/data/film.mp4", noise)
	put("Games/Noise/noise.dat", noise)
	put("Games/Noise/noise2.dat", noise)
	put("Work/project/app.dll", text)
	put("Work/project/more.dll", text)
	p.put("Work/project/.git/config", 10)
	put("Shop/shop.exe", text)
	put("Shop/steamapps/common/Racer2/r.dat", text)
	put("Shop/steamapps/common/Racer2/s.dat", text)

	files, total, fits := squeezeFiles(ctx, p.path("Games/Racer"))
	if !fits || len(files) != 2 || total != int64(2*len(text)+len(noise)) {
		t.Errorf("files %d, %d bytes, %v", len(files), total, fits)
	}
	if x := squeezeRatio(ctx, files); x > 0.2 {
		t.Errorf("words: %v is left", x)
	}
	files, _, _ = squeezeFiles(ctx, p.path("Games/Noise"))
	if x := squeezeRatio(ctx, files); x < 0.98 {
		t.Errorf("noise: %v is left", x)
	}
	if _, _, fits := squeezeFiles(ctx, p.path("Work/project")); fits {
		t.Error("the folder of a programmer")
	}

	l := outermostLast([]candidate{{name: "Shop", path: p.path("Shop")}, {name: "Racer 2", path: p.path("Shop/steamapps/common/Racer2")}, {name: "again", path: p.path("Shop/steamapps/common/Racer2")}, {name: "Windows", path: env("SystemRoot")}})
	if len(l) != 1 || l[0].name != "Racer 2" {
		t.Errorf("candidates %+v", l)
	}

	if !canPlayNetwork { // Wine has no such files; the real Windows tries it by itself first
		t.Log("works here:", squeezeWorks(p.path("data")), trySqueeze(p.path("data/again.bin")))
		return
	}
	oldP, oldG := leastProgram, leastGain
	leastProgram, leastGain = 1<<20, 1<<20
	squeezeCandidates = func() []candidate {
		return []candidate{{name: "Racer", path: p.path("Games/Racer"), game: true}, {name: "Noise", path: p.path("Games/Noise")}, {name: "Project", path: p.path("Work/project")}}
	}
	defer func() { leastProgram, leastGain, squeezeCandidates = oldP, oldG, programFolders }()
	scan := func() Squeezable {
		t.Helper()
		l := p.e.squeezeList(ctx, r)
		if len(l) != 1 || l[0].Name != "Racer" {
			t.Fatalf("list %+v", l)
		}
		p.e.squeezable = map[string]Squeezable{l[0].ID: l[0]}
		return l[0]
	}
	s := scan()
	if s.Done || !s.Game || s.Bytes < int64(len(text)) || s.Bytes > int64(2*len(text)) {
		t.Errorf("before %+v", s)
	}
	won, err := p.e.squeeze(ctx, r, s.ID, true)
	if err != nil || won < int64(len(text)) || realSize(exe) == int64(len(text)) {
		t.Errorf("made smaller: %d %v", won, err)
	}
	if s = scan(); !s.Done || s.Bytes != won {
		t.Errorf("after %+v", s)
	}
	if won, err := p.e.squeeze(ctx, r, s.ID, false); err != nil || won >= 0 || realSize(exe) != int64(len(text)) {
		t.Errorf("unpacked: %d %v", won, err)
	}
	if s = scan(); s.Done {
		t.Errorf("back %+v", s)
	}
	was := map[string]squeezed{}
	if p.e.load("squeezed.json", &was); len(was) != 0 {
		t.Errorf("still written down: %+v", was)
	}
	stopped, stop := context.WithCancel(ctx)
	stop()
	if _, err := p.e.squeeze(stopped, r, s.ID, true); err != nil && !strings.Contains(err.Error(), "smaller") {
		t.Error("stopped:", err)
	}
	if _, err := p.e.squeeze(ctx, r, "zip:"+strings.ToLower(filepath.Dir(exe))+"x", true); err == nil {
		t.Error("an unknown program")
	}
}
