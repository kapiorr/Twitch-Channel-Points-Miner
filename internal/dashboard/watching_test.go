package dashboard

import (
	"reflect"
	"testing"
)

func TestStore_RecordWatching(t *testing.T) {
	watched := func(store *Store) []string {
		var names []string
		for _, info := range store.Streamers() {
			if info.Watching {
				names = append(names, info.Name)
			}
		}
		return names
	}
	setupTwo := func(t *testing.T) *Store {
		store, _, _ := setup(t)
		store.RecordSnapshot("alice", 1000, true)
		store.RecordSnapshot("bob", 500, true)
		return store
	}

	t.Run("the watched streamer changes", func(t *testing.T) {
		store := setupTwo(t)
		store.RecordWatching([]string{"alice"})

		store.RecordWatching([]string{"Bob"})

		if got, want := watched(store), []string{"bob"}; !reflect.DeepEqual(got, want) {
			t.Errorf("watching %q, want %q", got, want)
		}
	})

	t.Run("nobody is watched any more", func(t *testing.T) {
		store := setupTwo(t)
		store.RecordWatching([]string{"alice", "bob"})

		store.RecordWatching(nil)

		if got := watched(store); got != nil {
			t.Errorf("watching %q, want nobody", got)
		}
	})

	t.Run("a watched streamer goes offline", func(t *testing.T) {
		store := setupTwo(t)
		store.RecordWatching([]string{"alice", "bob"})

		store.RecordEvent("STREAMER_OFFLINE", "alice went offline.")

		if got, want := watched(store), []string{"bob"}; !reflect.DeepEqual(got, want) {
			t.Errorf("watching %q, want %q", got, want)
		}
	})

	t.Run("a streamer nobody recorded", func(t *testing.T) {
		store := setupTwo(t)

		store.RecordWatching([]string{"carol"})

		if store.Known("carol") {
			t.Error("carol was added without a balance")
		}
	})
}
