package stoppable

import (
	"testing"
	"time"
)

func TestGroup(t *testing.T) {
	t.Run("the end waits for running work", func(t *testing.T) {
		var group Group
		release := make(chan struct{})
		finished := false
		group.Go(func() {
			<-release
			finished = true
		})
		time.AfterFunc(5*time.Millisecond, func() { close(release) })

		if !group.End(5 * time.Second) {
			t.Error("End = out of time, want everything finished")
		}
		if !finished {
			t.Error("End returned before the work was done")
		}
	})

	t.Run("the end gives up on work that hangs", func(t *testing.T) {
		var group Group
		release := make(chan struct{})
		defer close(release)
		group.Go(func() { <-release })

		if group.End(time.Millisecond) {
			t.Error("End = everything finished, want it out of time")
		}
	})

	t.Run("no work starts after the end", func(t *testing.T) {
		var group Group
		group.End(time.Second)

		started := false
		if group.Do(func() { started = true }) || started {
			t.Error("Do ran work after the end")
		}
	})
}
