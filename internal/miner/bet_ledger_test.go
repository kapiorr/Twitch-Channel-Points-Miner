package miner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kWAYTV/twitch-points-miner/internal/prediction"
)

func TestBetLedger(t *testing.T) {
	t.Run("a second session of the same account", func(t *testing.T) {
		// The folder is in the way of a file, so nothing can be saved.
		blocked := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(blocked, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(blocked, "open_bets.json")
		first, _ := betLedger(path)
		if err := first.Send(prediction.SentBet{EventID: "ev-1"}); err == nil {
			t.Fatal("Send = nil, want the file to be impossible to write")
		}

		second, _ := betLedger(path)

		if !second.Knows("ev-1") {
			t.Error("the second session doesn't know the bet of the first")
		}
	})
}

func TestBetLedgerPathFor(t *testing.T) {
	if got, want := betLedgerPathFor(" Alice "), filepath.Join("log", "open_bets.alice.json"); got != want {
		t.Errorf("betLedgerPathFor = %q, want %q", got, want)
	}
	if got := betLedgerPathFor(""); got != "" {
		t.Errorf("betLedgerPathFor(no name) = %q, want none", got)
	}
}
