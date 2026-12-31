package miner

import (
	"fmt"
	"path/filepath"
	"sync"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/logging"
	"github.com/kWAYTV/twitch-points-miner/internal/prediction"
)

// openLedgers are the bet ledgers of this run by path. A session that starts
// after a reload shares the ledger of the one before it, so a bet is known
// even when its file could not be written.
var openLedgers = struct {
	sync.Mutex
	byPath map[string]*prediction.Ledger
}{byPath: make(map[string]*prediction.Ledger)}

// betLedger returns the ledger kept at path, which it reads the first time.
func betLedger(path string) (*prediction.Ledger, error) {
	openLedgers.Lock()
	defer openLedgers.Unlock()
	if ledger := openLedgers.byPath[path]; ledger != nil {
		return ledger, nil
	}
	ledger, err := prediction.OpenLedger(path)
	openLedgers.byPath[path] = ledger
	return ledger, err
}

// betLedgerPathFor is where an account's unsettled bets are kept between runs.
func betLedgerPathFor(username string) string {
	return accountFile("open_bets", username)
}

// accountFile is where one kind of an account's state is kept between runs.
func accountFile(kind, username string) string {
	safeUsername := logging.SanitizeFilename(domain.LoginKey(username))
	if safeUsername == "" {
		return ""
	}
	return filepath.Join("log", fmt.Sprintf("%s.%s.json", kind, safeUsername))
}
