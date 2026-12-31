package pubsub

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/prediction"
)

const (
	betMade = `{"type":"prediction-made","data":{"prediction":{"event_id":"ev-1"}}}`
	betWon  = `{"type":"prediction-result","data":{"prediction":{"event_id":"ev-1","result":{"type":"WIN","points_won":75}}}}`
)

// whoWinsUpdated is whoWinsCreated told again in an update, and
// whoWinsResolved the same event won by Yes.
var (
	whoWinsUpdated  = strings.Replace(whoWinsCreated, "event-created", "event-updated", 1)
	whoWinsResolved = strings.Replace(whoWinsUpdated, `"status":"ACTIVE"`, `"status":"RESOLVED","winning_outcome_id":"yes"`, 1)

	errNoAnswer = errors.New("timeout awaiting response headers")
)

func bettors() []*domain.Streamer { return []*domain.Streamer{bettor()} }

func reopened(t *testing.T, path string) *prediction.Ledger {
	t.Helper()
	bets, err := prediction.OpenLedger(path)
	if err != nil {
		t.Fatalf("OpenLedger: %v", err)
	}
	return bets
}

func (h *harness) checkBets(t *testing.T, want int) {
	t.Helper()
	if got := len(h.account.Bets); got != want {
		t.Errorf("%d bets sent, want %d", got, want)
	}
}

func (h *harness) checkSettled(t *testing.T, want ...string) {
	t.Helper()
	var got []string
	for _, bet := range h.settled {
		got = append(got, bet.Result)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("results recorded = %q, want %q", got, want)
	}
}

func TestClient_acrossSessions(t *testing.T) {
	t.Run("an event the last session bet on, still open", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "bets.json")
		betPlaced(t, world{streamers: bettors(), bets: reopened(t, path)})
		h := setup(world{streamers: bettors(), bets: reopened(t, path)})

		h.receive(t, "predictions-channel-v1.123", whoWinsUpdated)

		if len(h.timers) != 0 {
			t.Errorf("%d bets scheduled, want none", len(h.timers))
		}
	})

	for name, message := range map[string][2]string{
		"the account hears the result": {"predictions-user-v1.999", betWon},
		"the channel hears the result": {"predictions-channel-v1.123", whoWinsResolved},
	} {
		t.Run("a bet of the last session, "+name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bets.json")
			first := betPlaced(t, world{streamers: bettors(), bets: reopened(t, path)})
			h := setup(world{streamers: bettors(), bets: reopened(t, path)})

			h.receive(t, message[0], message[1])

			first.receive(t, message[0], message[1])
			want := []prediction.SettledBet{{
				Streamer: "tester", Title: "who wins", Strategy: "MOST_VOTED", Outcome: "Yes", Stake: 50,
				Voters: 10, TotalVoters: 15, Pool: 100, TotalPool: 150, Result: "WIN", Gained: 25,
			}}
			if !reflect.DeepEqual(h.settled, want) {
				t.Errorf("settled = %+v, want %+v", h.settled, want)
			}
		})
	}

	t.Run("a bet on a channel that is not mined any more", func(t *testing.T) {
		bets := prediction.NewLedger("")
		betPlaced(t, world{streamers: bettors(), bets: bets})
		h := setup(world{bets: bets})

		h.receive(t, "predictions-user-v1.999", betWon)

		h.checkSettled(t, "WIN")
	})

	t.Run("a bet made by hand before a reload", func(t *testing.T) {
		bets := prediction.NewLedger("")
		setup(world{bets: bets}).receive(t, "predictions-user-v1.999", betMade)
		h := setup(world{streamers: bettors(), bets: bets})

		h.receive(t, "predictions-channel-v1.123", whoWinsUpdated)

		if len(h.timers) != 0 {
			t.Errorf("%d bets scheduled, want none", len(h.timers))
		}
	})

	t.Run("a result that never came", func(t *testing.T) {
		bets := prediction.NewLedger("")
		betPlaced(t, world{streamers: bettors(), bets: bets})

		h := setup(world{streamers: bettors(), bets: bets, now: noon.Add(25 * time.Hour)})

		want := []string{"BET_GENERAL: EventPrediction: tester - who wins - Result: unknown, Twitch never sent it"}
		if !reflect.DeepEqual(h.logger.Lines, want) {
			t.Errorf("lines = %q, want %q", h.logger.Lines, want)
		}
		if got := bets.Awaited(); got != nil {
			t.Errorf("still waiting for %+v", got)
		}
	})
}

func TestClient_stopped(t *testing.T) {
	t.Run("a bet that comes due after the session ended", func(t *testing.T) {
		h := betDue(t, world{streamers: bettors(), endpoint: "ws://127.0.0.1:1"})
		stop := make(chan struct{})
		close(stop)
		h.client.Start(stop)

		h.timers[0].fire()

		h.checkBets(t, 0)
	})

	t.Run("the end of the session waits for a bet being sent", func(t *testing.T) {
		h := betDue(t, world{streamers: bettors()})
		sending, answer := make(chan struct{}), make(chan struct{})
		h.account.OnBet = func() {
			close(sending)
			<-answer
		}
		go h.timers[0].fire()
		<-sending
		time.AfterFunc(5*time.Millisecond, func() { close(answer) })

		if !h.client.Finish(5 * time.Second) {
			t.Fatal("Finish ran out of time")
		}

		if got := h.client.bets.Awaited(); len(got) != 1 || !got[0].Placed {
			t.Errorf("awaited = %+v, want the bet that was placed", got)
		}
	})
}

// The bet outlives its session, and the next one hears that Twitch took it
// before the answer reaches the first.
func TestClient_betAnsweredAfterAReload(t *testing.T) {
	bets := prediction.NewLedger("")
	first := betDue(t, world{streamers: bettors(), bets: bets})
	var second *harness
	first.account.OnBet = func() {
		second = setup(world{streamers: bettors(), bets: bets})
		second.receive(t, "predictions-user-v1.999", betMade)
	}

	first.timers[0].fire()

	if got := len(first.gains) + len(second.gains); got != 1 {
		t.Errorf("the stake was taken off %d times, want once", got)
	}
}

func TestClient_betMadeByHand(t *testing.T) {
	h := betDue(t, world{streamers: bettors()})

	h.receive(t, "predictions-user-v1.999", betMade)
	h.timers[0].fire()
	h.receive(t, "predictions-user-v1.999", betWon)

	h.checkBets(t, 0)
	h.checkSettled(t)
	want := []string{betStartLine, "BET_GENERAL: Skip bet for Tester: a bet was already made on it"}
	if !reflect.DeepEqual(h.logger.Lines, want) {
		t.Errorf("lines = %q, want %q", h.logger.Lines, want)
	}
}

func TestClient_betWithoutAnAnswer(t *testing.T) {
	const failedLine = "error BET_FAILED: prediction Tester: timeout awaiting response headers"
	unanswered := func(t *testing.T) *harness {
		h := betDue(t, world{streamers: bettors()})
		h.account.BetErr = errNoAnswer
		h.timers[0].fire()
		return h
	}

	t.Run("Twitch took it", func(t *testing.T) {
		h := unanswered(t)

		h.receive(t, "predictions-user-v1.999", betMade)
		h.receive(t, "predictions-user-v1.999", betWon)

		h.checkSettled(t, "WIN")
		if want := []string{betStartLine, failedLine, betPlacedLine, betWonLine}; !reflect.DeepEqual(h.logger.Lines, want) {
			t.Errorf("lines = %q, want %q", h.logger.Lines, want)
		}
		if want := []gain{{"tester", -50, "PREDICTION", 0}}; !reflect.DeepEqual(h.gains, want) {
			t.Errorf("gains = %+v, want %+v", h.gains, want)
		}
	})

	t.Run("Twitch says so before the bet times out", func(t *testing.T) {
		h := betDue(t, world{streamers: bettors()})
		h.account.BetErr = errNoAnswer
		h.account.OnBet = func() { h.receive(t, "predictions-user-v1.999", betMade) }

		h.timers[0].fire()

		if want := []string{betStartLine, betPlacedLine}; !reflect.DeepEqual(h.logger.Lines, want) {
			t.Errorf("lines = %q, want %q", h.logger.Lines, want)
		}
	})

	t.Run("only the channel's result is heard", func(t *testing.T) {
		h := unanswered(t)

		h.receive(t, "predictions-channel-v1.123", whoWinsResolved)

		h.checkSettled(t)
	})
}

// The account's result arrives while the channel's is being recorded.
func TestClient_resultHeardTwiceAtOnce(t *testing.T) {
	h := betPlaced(t, world{streamers: bettors()})
	results := 0
	h.client.onBetSettled = func(prediction.SettledBet) {
		results++
		if results == 1 {
			h.receive(t, "predictions-user-v1.999", betWon)
		}
	}

	h.receive(t, "predictions-channel-v1.123", whoWinsResolved)

	if results != 1 {
		t.Errorf("one bet was settled %d times", results)
	}
}
