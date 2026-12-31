package domain

import (
	"strconv"
	"sync"
	"testing"
)

// The race detector fails this test when a balance or a goal is not guarded.
func TestStreamer_sharedState(t *testing.T) {
	const workers, rounds = 4, 200
	s := &Streamer{}
	var running sync.WaitGroup
	for w := 0; w < workers; w++ {
		running.Add(1)
		go func() {
			defer running.Done()
			for i := 0; i < rounds; i++ {
				s.ChangePoints(func(points int) int { return points + 1 })
				s.SetMultipliers([]ActiveMultiplier{{Factor: 1}})
				_, _ = s.HasActiveMultipliers(), s.TotalMultiplier()
				id := strconv.Itoa(i % 5)
				s.SetGoal(&CommunityGoal{ID: id})
				_, _ = s.Goal(id), s.HasOpenGoal()
				s.DeleteGoal(id)
			}
		}()
	}
	running.Wait()

	if got, want := s.Points(), workers*rounds; got != want {
		t.Errorf("Points() = %d, want %d: a change was lost", got, want)
	}
}

func TestStreamer_HasOpenGoal(t *testing.T) {
	tests := []struct {
		name  string
		goals map[string]*CommunityGoal
		want  bool
	}{
		{"a started goal in stock", map[string]*CommunityGoal{"goal-1": {Status: "STARTED", IsInStock: true}}, true},
		{"a started goal out of stock", map[string]*CommunityGoal{"goal-1": {Status: "STARTED", IsInStock: false}}, false},
		{"an ended goal in stock", map[string]*CommunityGoal{"goal-1": {Status: "ENDED", IsInStock: true}}, false},
		{"a goal started in lower case", map[string]*CommunityGoal{"goal-1": {Status: "started", IsInStock: true}}, false},
		{
			"an ended goal and a started one",
			map[string]*CommunityGoal{"goal-1": {Status: "ENDED", IsInStock: true}, "goal-2": {Status: "STARTED", IsInStock: true}},
			true,
		},
		{"a nil goal", map[string]*CommunityGoal{"goal-1": nil}, false},
		{"no goals", map[string]*CommunityGoal{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (&Streamer{CommunityGoals: tt.goals}).HasOpenGoal(); got != tt.want {
				t.Errorf("HasOpenGoal() with %v = %t, want %t", tt.goals, got, tt.want)
			}
		})
	}
}
