package prediction

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/jsonfile"
)

const (
	ledgerVersion = 1
	// resultDeadline is how long a result can take. Twitch refunds an event
	// its channel leaves unresolved for a day.
	resultDeadline = 25 * time.Hour
)

// Ledger remembers the events the account has bet on, across sessions and
// restarts, so that none is bet on twice and no result is recorded twice. It
// is safe for concurrent use.
type Ledger struct {
	path string

	mu      sync.Mutex
	entries map[string]ledgerEntry
}

// ledgerEntry is one event that is not to be bet on again. Bet is the bet
// whose result is awaited; nil when there is none.
type ledgerEntry struct {
	At  time.Time `json:"at"`
	Bet *SentBet  `json:"bet,omitempty"`
}

type ledgerFile struct {
	Version int                    `json:"version"`
	Events  map[string]ledgerEntry `json:"events"`
}

// NewLedger returns an empty ledger kept at path, or only in memory when path
// is empty.
func NewLedger(path string) *Ledger {
	return &Ledger{path: path, entries: make(map[string]ledgerEntry)}
}

// OpenLedger returns the ledger saved at path. It is empty, but usable, when
// the file can't be read; only a file that exists is worth an error.
func OpenLedger(path string) (*Ledger, error) {
	ledger := NewLedger(path)
	if path == "" {
		return ledger, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return ledger, nil
	}
	if err != nil {
		return ledger, err
	}
	var saved ledgerFile
	if err := json.Unmarshal(raw, &saved); err != nil {
		return ledger, &fs.PathError{Op: "read", Path: path, Err: err}
	}
	if saved.Version != ledgerVersion {
		return ledger, &fs.PathError{Op: "read", Path: path, Err: fmt.Errorf("unknown version %d", saved.Version)}
	}
	if saved.Events != nil {
		ledger.entries = saved.Events
	}
	return ledger, nil
}

// Knows reports whether the account has already bet on an event.
func (l *Ledger) Knows(eventID string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, known := l.entries[eventID]
	return known
}

// Send notes a bet that is about to be sent. The bet is remembered even when
// saving it fails.
func (l *Ledger) Send(bet SentBet) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries[bet.EventID] = ledgerEntry{At: bet.SentAt, Bet: &bet}
	return l.save()
}

// Withdraw forgets a bet that was not sent after all.
func (l *Ledger) Withdraw(eventID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, eventID)
	_ = l.save()
}

// Placed notes that Twitch took a bet. It reports false when that was noted
// before.
func (l *Ledger) Placed(eventID string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry := l.entries[eventID]
	if entry.Bet == nil {
		return true
	}
	if entry.Bet.Placed {
		return false
	}
	placed := *entry.Bet
	placed.Placed = true
	entry.Bet = &placed
	l.entries[eventID] = entry
	_ = l.save()
	return true
}

// Close stops waiting for an event's result and keeps the event from being
// bet on again. It reports whether a result was awaited, which is true once
// for each bet.
func (l *Ledger) Close(eventID string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, known := l.entries[eventID]
	if known && entry.Bet == nil {
		return false
	}
	awaited := entry.Bet != nil
	l.entries[eventID] = ledgerEntry{At: now}
	_ = l.save()
	return awaited
}

// Awaited returns the bets whose result is not known yet.
func (l *Ledger) Awaited() []SentBet {
	l.mu.Lock()
	defer l.mu.Unlock()
	var bets []SentBet
	for _, entry := range l.entries {
		if entry.Bet != nil {
			bets = append(bets, *entry.Bet)
		}
	}
	return bets
}

// DropOverdue forgets every event too old to hear about again, and returns
// the bets among them whose result never came.
func (l *Ledger) DropOverdue(now time.Time) []SentBet {
	l.mu.Lock()
	defer l.mu.Unlock()
	var overdue []SentBet
	dropped := false
	for eventID, entry := range l.entries {
		if now.Sub(entry.At) < resultDeadline {
			continue
		}
		if entry.Bet != nil {
			overdue = append(overdue, *entry.Bet)
		}
		delete(l.entries, eventID)
		dropped = true
	}
	if dropped {
		_ = l.save()
	}
	return overdue
}

func (l *Ledger) save() error {
	if l.path == "" {
		return nil
	}
	return jsonfile.SaveJSON(l.path, ledgerFile{Version: ledgerVersion, Events: l.entries})
}
