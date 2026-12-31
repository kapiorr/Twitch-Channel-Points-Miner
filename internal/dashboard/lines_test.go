package dashboard

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestStore_damagedFiles(t *testing.T) {
	t.Run("a sample after half a line", func(t *testing.T) {
		_, clock, dir := setup(t)
		writeFile(t, dir, "alice.points.jsonl", `{"t":1,"p":100}`+"\n"+`{"t":2,"p":1`)
		store := openStore(t, dir, clock)

		store.RecordPoint("alice", 200, 100, "WATCH")
		store.RecordPoint("alice", 300, 100, "WATCH")

		points, _, err := store.Points("alice", 0)
		want := []Point{{T: 1, P: 100}, {T: t0, P: 200, D: 100, R: "WATCH"}, {T: t0, P: 300, D: 100, R: "WATCH"}}
		if err != nil || !reflect.DeepEqual(points, want) {
			t.Errorf("Points = %+v, %v, want %+v", points, err, want)
		}
	})

	t.Run("a long line that is whole", func(t *testing.T) {
		store, _, dir := setup(t)
		reason := strings.Repeat("x", 3*readSize)
		writeFile(t, dir, "alice.points.jsonl", `{"t":1,"p":100,"r":"`+reason+`"}`+"\n"+`{"t":2,"p":200}`+"\n")

		points, _, err := store.Points("alice", 0)

		if want := []Point{{T: 1, P: 100, R: reason}, {T: 2, P: 200}}; err != nil || !reflect.DeepEqual(points, want) {
			t.Errorf("%d points, %v, want both", len(points), err)
		}
	})

	t.Run("a line that is too long", func(t *testing.T) {
		store, _, dir := setup(t)
		writeFile(t, dir, "alice.points.jsonl", `{"t":1,"p":100}`+"\n"+strings.Repeat("x", 3*maxLine)+"\n"+`{"t":2,"p":200}`+"\n")

		points, _, err := store.Points("alice", 0)

		if want := []Point{{T: 1, P: 100}, {T: 2, P: 200}}; err != nil || !reflect.DeepEqual(points, want) {
			t.Errorf("Points = %+v, %v, want %+v", points, err, want)
		}
	})

	t.Run("a file that can't be written is reported once", func(t *testing.T) {
		store, _, dir := setup(t)
		var logged []string
		store.LogTo(func(format string, args ...interface{}) { logged = append(logged, fmt.Sprintf(format, args...)) })
		replaceWithFolder(t, dir, "alice.points.jsonl")

		store.RecordPoint("alice", 100, 0, "")
		store.RecordPoint("alice", 200, 100, "")

		if len(logged) != 1 || !strings.HasPrefix(logged[0], "dashboard: history is not being saved: ") {
			t.Errorf("logged %q, want one line about history not being saved", logged)
		}
	})
}

// A long history gives the same answer as a scan of all of it, whatever since
// is, and reads only the end of the file for a recent one.
func TestLinesSince(t *testing.T) {
	const lines = 20000
	var file strings.Builder
	for i := 1; i <= lines; i++ {
		if i%977 == 0 {
			file.WriteString("{\"t\":12,\"p\n")
		}
		fmt.Fprintf(&file, "{\"t\":%d,\"p\":%d}\n", i*10, i)
	}
	store, _, dir := setup(t)
	writeFile(t, dir, "alice.points.jsonl", file.String())

	for _, since := range []int64{0, 1, 10, 11, 5005, 99990, 100000, 100001, 199990, 200000, 200001, 1 << 40} {
		t.Run(fmt.Sprint(since), func(t *testing.T) {
			points, prev, err := store.Points("alice", since)
			if err != nil {
				t.Fatal(err)
			}
			first := max(int((since+9)/10), 1)
			if want := max(lines-first+1, 0); len(points) != want || (want > 0 && points[0].P != first) {
				t.Errorf("%d points, want %d from %d on", len(points), want, first)
			}
			wantPrev := min(first-1, lines)
			if (prev == nil) != (wantPrev == 0) || (prev != nil && prev.P != wantPrev) {
				t.Errorf("previous = %+v, want %d", prev, wantPrev)
			}
		})
	}

	t.Run("a recent since reads little", func(t *testing.T) {
		read := 0
		if err := linesSince(filepath.Join(dir, "alice.points.jsonl"), lines*10, func(line []byte) { read += len(line) }); err != nil {
			t.Fatal(err)
		}
		if info, _ := os.Stat(filepath.Join(dir, "alice.points.jsonl")); read > 2*searchSpan || info.Size() < 4*searchSpan {
			t.Errorf("read %d of %d bytes, want at most %d", read, info.Size(), 2*searchSpan)
		}
	})
}
