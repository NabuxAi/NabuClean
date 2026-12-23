package engine

import (
	"bytes"
	"cmp"
	"compress/flate"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Squeezable is a program or a game that Windows can keep in less space. Its files stay complete and are unpacked while
// they are read, so everything works as before.
type Squeezable struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Path  string `json:"path"`
	Icon  string `json:"icon,omitempty"`
	Game  bool   `json:"game,omitempty"`
	Size  int64  `json:"size"`  // the length of all its files
	Bytes int64  `json:"bytes"` // about what comes back, or what has come back already
	Done  bool   `json:"done"`
	Open  bool   `json:"open,omitempty"` // it is running now
}

// squeezed is written down for the way back.
type squeezed struct {
	Name  string `json:"name"`
	Saved int64  `json:"saved"`
	Time  int64  `json:"time"`
}

// tight are the files that are small already.
var tight = map[string]bool{}

func init() {
	for _, x := range strings.Fields(".7z .aac .ace .appx .arj .avi .avif .br .bz2 .cab .cr2 .docx .flac .flv .gif .gz .heic .heif .iso .jar .jpeg .jpg .lz4 .lzma .m4a .m4v .mkv .mov .mp2 .mp3 .mp4 .mpeg .mpg .msix .ogg .ogv .opus .pdf .png .pptx .rar .rpf .tgz .ts .vhd .vhdx .webm .webp .whl .wim .wma .wmv .woff .woff2 .xlsx .xz .zip .zst") {
		tight[x] = true
	}
}

func worthSqueezing(x entry) bool {
	return !x.dir && !x.link && !x.cloud && !x.sys && x.full > 8<<10 && !tight[strings.ToLower(filepath.Ext(x.path))]
}

var (
	leastProgram = int64(300 << 20) // smaller programs are not worth a row
	leastGain    = int64(100 << 20)
	squeezeTime  = 90 * time.Second // what has not been looked at by then waits for the next time
)

type candidate struct {
	name, path, picture string
	game                bool
	size                int64 // as far as its installer told
}

var squeezeCandidates = programFolders // the tests bring their own

// squeezeList finds the programs and games it is worth it for, the big ones first. later is the number of those it did
// not get to.
func (e *Engine) squeezeList(ctx context.Context, r *reporter) (out []Squeezable, later int) {
	out = []Squeezable{}
	if !squeezeWorks(e.dir) {
		return out, 0
	}
	ctx, cancel := context.WithTimeout(ctx, squeezeTime)
	defer cancel()
	was := map[string]squeezed{}
	e.load("squeezed.json", &was)
	list := outermostLast(squeezeCandidates())
	first := func(c candidate) int64 {
		if _, ours := was[strings.ToLower(c.path)]; ours {
			return 1 << 62
		} else if c.size == 0 { // nobody told, so it may be a big one
			return 1 << 30
		}
		return c.size
	}
	slices.SortStableFunc(list, func(a, b candidate) int { return cmp.Compare(first(b), first(a)) })
	busy := runningFolders()
	var mu sync.Mutex
	var wg sync.WaitGroup
	gate := make(chan struct{}, 4)
	for _, c := range list {
		if gate <- struct{}{}; ctx.Err() != nil {
			<-gate
			mu.Lock()
			later++
			mu.Unlock()
			continue
		}
		wg.Add(1)
		go func() {
			defer func() {
				if ctx.Err() != nil {
					mu.Lock()
					later++
					mu.Unlock()
				}
				<-gate
				wg.Done()
			}()
			r.on(c.path)
			key := strings.ToLower(c.path)
			old, ours := was[key]
			s := Squeezable{ID: "zip:" + key, Name: c.name, Path: c.path, Game: c.game, Open: slices.ContainsFunc(busy, func(p string) bool { return within(p, c.path) })}
			files, total, fits := squeezeFiles(ctx, c.path)
			if s.Size = total; !fits || ctx.Err() != nil || (total < leastProgram && !ours) {
				return
			}
			small := smallAlready(ctx, files, ours)
			switch {
			case ours && small > old.Saved/4:
				s.Done, s.Bytes = true, small
			case small > total/12: // somebody else has done it
				return
			default:
				if s.Bytes = int64(float64(sumFull(files)) * (1 - squeezeRatio(ctx, files))); s.Bytes < leastGain || s.Bytes < total/12 {
					return
				}
			}
			if ctx.Err() != nil {
				return
			}
			s.Icon = pictureOf(c)
			mu.Lock()
			out = append(out, s)
			mu.Unlock()
		}()
	}
	wg.Wait()
	slices.SortFunc(out, func(a, b Squeezable) int {
		return cmp.Or(compareBool(a.Done, b.Done), cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(a.ID, b.ID))
	})
	return out, later
}

// outermostLast leaves out folders that hold other programs, such as the one of a shop with all its games.
func outermostLast(l []candidate) []candidate {
	var out []candidate
	seen := map[string]bool{}
	for i, c := range l {
		k := strings.ToLower(c.path)
		if seen[k] || protected(c.path) || slices.ContainsFunc(l, func(x candidate) bool { return !samePath(x.path, l[i].path) && within(x.path, l[i].path) }) {
			continue
		}
		seen[k] = true
		out = append(out, c)
	}
	return out
}

// squeezeFiles lists what can be made smaller. Folders of programmers and games that read their files past Windows are
// left alone.
func squeezeFiles(ctx context.Context, dir string) (files []entry, total int64, fits bool) {
	var mu sync.Mutex
	var no atomic.Bool
	walk(ctx, []string{dir}, 4, func(x entry) bool {
		name := strings.ToLower(filepath.Base(x.path))
		if name == ".git" || name == "dstorage.dll" || name == "dstoragecore.dll" {
			no.Store(true)
		}
		if no.Load() {
			return false
		}
		if x.dir {
			return !x.link
		}
		mu.Lock()
		total += x.full
		if worthSqueezing(x) {
			files = append(files, x)
		}
		mu.Unlock()
		return true
	}, nil)
	slices.SortFunc(files, func(a, b entry) int {
		return cmp.Or(cmp.Compare(b.full, a.full), cmp.Compare(a.path, b.path))
	})
	return files, total, !no.Load()
}

func sumFull(l []entry) (n int64) {
	for _, x := range l {
		n += x.full
	}
	return n
}

// smallAlready tells how much the biggest files take less than their length. When none of the first ones does, the
// rest is only looked at if it has to be exact.
func smallAlready(ctx context.Context, files []entry, exact bool) (n int64) {
	for i, x := range files[:min(len(files), 400)] {
		if ctx.Err() != nil || (i == 32 && n == 0 && !exact) {
			break
		}
		n += max(0, x.full-realSize(x.path))
	}
	return n
}

// squeezeRatio packs samples from all over the files and gives how much is left of them. Nothing is promised that has
// not been tried.
func squeezeRatio(ctx context.Context, files []entry) float64 {
	const samples, piece, block = 64, 64 << 10, 16 << 10
	all := sumFull(files)
	if all == 0 {
		return 1
	}
	raw, small := 0, 0
	buf := make([]byte, piece)
	var out bytes.Buffer
	w, _ := flate.NewWriter(&out, flate.BestSpeed)
	i, before := 0, int64(0)
	for n := range int64(samples) {
		at := all/samples*n + all/samples/2
		for i < len(files)-1 && at >= before+files[i].full {
			before += files[i].full
			i++
		}
		if ctx.Err() != nil {
			return 1
		}
		f, err := os.Open(files[i].path)
		if err != nil {
			continue
		}
		size, _ := f.ReadAt(buf, max(0, min(at-before, files[i].full-piece)))
		f.Close()
		for b := buf[:size]; len(b) > 0; b = b[min(block, len(b)):] {
			part := b[:min(block, len(b))]
			out.Reset()
			w.Reset(&out)
			_, _ = w.Write(part)
			_ = w.Close()
			raw += len(part)
			small += min(len(part), out.Len()+len(part)/50) // Windows packs a little less tightly
		}
	}
	if raw == 0 {
		return 1
	}
	return float64(small) / float64(raw)
}

var (
	errNoUse = errors.New("it does not get smaller")
	errOpen  = errors.New("a program has it open")
)

// squeeze works on the files of a program, or unpacks them again, and tells how much room came of it.
func (e *Engine) squeeze(ctx context.Context, r *reporter, id string, small bool) (int64, error) {
	e.mu.Lock()
	s, ok := e.squeezable[id]
	e.mu.Unlock()
	if !ok || protected(s.Path) || !isDir(s.Path) {
		return 0, errUnknown
	}
	key := strings.ToLower(s.Path)
	files, _, _ := squeezeFiles(ctx, s.Path)
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if !small {
		if need := smallAlready(ctx, files, true); freeOn(s.Path) >= 0 && freeOn(s.Path) < need+need/4+1<<30 {
			return 0, errRoom
		}
	}
	was := map[string]squeezed{}
	e.load("squeezed.json", &was)
	if small { // before the first file, so that the way back is there whatever happens
		if _, there := was[key]; !there {
			was[key] = squeezed{Name: s.Name, Time: time.Now().Unix()}
			if err := e.save("squeezed.json", was); err != nil {
				return 0, err
			}
		}
	}
	all, done := max(1, sumFull(files)), atomic.Int64{}
	var won, busy, failed atomic.Int64
	work := make(chan entry)
	var wg sync.WaitGroup
	for range max(1, min(4, runtime.NumCPU()/2)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for x := range work {
				r.on(x.path)
				before := realSize(x.path)
				var err error
				if small {
					err = squeezeFile(x.path)
				} else {
					err = unpackFile(x.path)
				}
				switch {
				case err == nil:
					won.Add(before - realSize(x.path))
				case errors.Is(err, errOpen):
					busy.Add(1)
				case !errors.Is(err, errNoUse):
					failed.Add(1)
				}
				r.part(float64(done.Add(x.full)) / float64(all))
			}
		}()
	}
feed:
	for _, x := range files {
		select {
		case work <- x:
		case <-ctx.Done():
			break feed
		}
	}
	close(work)
	wg.Wait()
	left := smallAlready(context.WithoutCancel(ctx), files, true) // also after a stop: the way back hangs on it
	if small && left > 0 {
		w := was[key]
		w.Saved = left
		was[key] = w
	} else if left < 1<<20 {
		delete(was, key)
	}
	if err := e.save("squeezed.json", was); err != nil {
		return won.Load(), err
	}
	if n := busy.Load() + failed.Load(); n > 0 {
		r.skipped.Add(n)
	}
	if won.Load() == 0 && ctx.Err() == nil {
		if busy.Load() > 0 {
			return 0, errOpen
		}
		return 0, errNoUse
	}
	return won.Load(), nil
}

// provedSqueeze remembers that this PC can do it.
var provedSqueeze struct {
	sync.Mutex
	asked, works bool
}

// squeezeWorks tries it with a file of our own before anything of the user is touched: it has to get smaller, to read the
// same, and to come back.
func squeezeWorks(dir string) bool {
	provedSqueeze.Lock()
	defer provedSqueeze.Unlock()
	if provedSqueeze.asked {
		return provedSqueeze.works
	}
	provedSqueeze.asked = true
	provedSqueeze.works = trySqueeze(filepath.Join(dir, "try.bin")) == nil
	return provedSqueeze.works
}

func trySqueeze(p string) error {
	want := bytes.Repeat([]byte("NabuClean tries this file first, before it touches one of yours. "), 16<<10)
	if err := os.WriteFile(p, want, 0o600); err != nil {
		return err
	}
	defer os.Remove(p)
	same := func() error {
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		got, err := io.ReadAll(f)
		if err != nil || !bytes.Equal(got, want) {
			return errors.New("the file reads differently")
		}
		return nil
	}
	if err := squeezeFile(p); err != nil {
		return err
	}
	if n := realSize(p); n <= 0 || n > int64(len(want))/2 {
		return errNoUse
	}
	if err := same(); err != nil {
		return err
	}
	if err := unpackFile(p); err != nil {
		return err
	}
	if n := realSize(p); n < int64(len(want)) {
		return errors.New("the file did not come back")
	}
	return same()
}
