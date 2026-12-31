package prediction

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
)

var sentAt = time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)

func sentBet() SentBet {
	return SentBet{
		EventID:   "ev-1",
		Streamer:  "alice",
		ChannelID: "123",
		Title:     "who wins",
		Strategy:  domain.StrategyKelly,
		Outcomes:  []Outcome{{ID: "yes", Title: "Yes", TotalPoints: 100}},
		Decision:  Decision{OutcomeID: "yes", Amount: 50},
		Basis:     Basis{Voters: 10, TotalVoters: 15},
		SentAt:    sentAt,
	}
}

func openLedger(t *testing.T, path string) *Ledger {
	t.Helper()
	ledger, err := OpenLedger(path)
	if err != nil {
		t.Fatalf("OpenLedger: %v", err)
	}
	return ledger
}

func TestLedger(t *testing.T) {
	t.Run("a bet sent before a restart", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "log", "bets.json")
		if err := openLedger(t, path).Send(sentBet()); err != nil {
			t.Fatalf("Send: %v", err)
		}

		ledger := openLedger(t, path)

		if !ledger.Knows("ev-1") {
			t.Error("the event is unknown after a restart")
		}
		if got, want := ledger.Awaited(), []SentBet{sentBet()}; !reflect.DeepEqual(got, want) {
			t.Errorf("awaited = %+v, want %+v", got, want)
		}
	})

	t.Run("a bet Twitch took before a restart", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "bets.json")
		before := openLedger(t, path)
		before.Send(sentBet())
		before.Placed("ev-1")

		want := sentBet()
		want.Placed = true
		if got := openLedger(t, path).Awaited(); !reflect.DeepEqual(got, []SentBet{want}) {
			t.Errorf("awaited = %+v, want %+v", got, want)
		}
	})

	t.Run("a result is awaited once", func(t *testing.T) {
		ledger := NewLedger("")
		ledger.Send(sentBet())

		if got := []bool{ledger.Close("ev-1", sentAt), ledger.Close("ev-1", sentAt)}; !reflect.DeepEqual(got, []bool{true, false}) {
			t.Errorf("Close, Close = %v, want true, false", got)
		}
		if !ledger.Knows("ev-1") {
			t.Error("a settled event could be bet on again")
		}
	})

	t.Run("a bet made by hand", func(t *testing.T) {
		ledger := NewLedger("")

		if ledger.Close("ev-1", sentAt) {
			t.Error("Close = a result was awaited, want none")
		}
		if !ledger.Knows("ev-1") {
			t.Error("the event could be bet on again")
		}
	})

	t.Run("a bet withdrawn", func(t *testing.T) {
		ledger := NewLedger("")
		ledger.Send(sentBet())

		ledger.Withdraw("ev-1")

		if ledger.Knows("ev-1") {
			t.Error("the event can't be bet on, want it free again")
		}
	})

	t.Run("a result that never came", func(t *testing.T) {
		ledger := NewLedger("")
		ledger.Send(sentBet())

		if got := ledger.DropOverdue(sentAt.Add(24 * time.Hour)); got != nil {
			t.Errorf("overdue after a day = %+v, want none", got)
		}
		if got, want := ledger.DropOverdue(sentAt.Add(25*time.Hour)), []SentBet{sentBet()}; !reflect.DeepEqual(got, want) {
			t.Errorf("overdue after 25 hours = %+v, want %+v", got, want)
		}
		if ledger.Knows("ev-1") {
			t.Error("the overdue event is still kept")
		}
	})

	for name, content := range map[string]string{
		"a file that is not JSON":   "{",
		"a file of a later version": `{"version":2}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bets.json")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}

			ledger, err := OpenLedger(path)

			if err == nil || ledger == nil {
				t.Fatalf("OpenLedger = %v, %v, want an empty ledger and an error", ledger, err)
			}
			if err := ledger.Send(sentBet()); err != nil {
				t.Errorf("Send = %v, want the ledger to be usable", err)
			}
		})
	}
}
