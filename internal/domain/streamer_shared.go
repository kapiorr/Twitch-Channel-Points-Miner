package domain

import "maps"

// Points is the balance on the streamer's channel.
func (s *Streamer) Points() int {
	s.sharedMu.Lock()
	defer s.sharedMu.Unlock()
	return s.ChannelPoints
}

// SetPoints replaces the balance.
func (s *Streamer) SetPoints(points int) {
	s.ChangePoints(func(int) int { return points })
}

// ChangePoints works out a new balance from the one before it, and returns both.
func (s *Streamer) ChangePoints(change func(points int) int) (before, after int) {
	s.sharedMu.Lock()
	defer s.sharedMu.Unlock()
	before = s.ChannelPoints
	s.ChannelPoints = change(before)
	return before, s.ChannelPoints
}

// Spend takes points off the balance, which never goes below zero.
func (s *Streamer) Spend(points int) {
	s.ChangePoints(func(balance int) int { return max(balance-points, 0) })
}

// SetMultipliers replaces what the account's points on the channel are
// multiplied by. The slice must not change afterwards.
func (s *Streamer) SetMultipliers(multipliers []ActiveMultiplier) {
	s.sharedMu.Lock()
	defer s.sharedMu.Unlock()
	s.ActiveMultipliers = multipliers
}

func (s *Streamer) multipliers() []ActiveMultiplier {
	s.sharedMu.Lock()
	defer s.sharedMu.Unlock()
	return s.ActiveMultipliers
}

func (s *Streamer) HasActiveMultipliers() bool {
	return len(s.multipliers()) > 0
}

func (s *Streamer) TotalMultiplier() float64 {
	total := 0.0
	for _, mult := range s.multipliers() {
		total += mult.Factor
	}
	return total
}

// SetGoals replaces all of the streamer's community goals.
func (s *Streamer) SetGoals(goals map[string]*CommunityGoal) {
	s.sharedMu.Lock()
	defer s.sharedMu.Unlock()
	s.CommunityGoals = maps.Clone(goals)
}

// SetGoal adds a community goal, or replaces the one of the same ID.
func (s *Streamer) SetGoal(goal *CommunityGoal) {
	s.sharedMu.Lock()
	defer s.sharedMu.Unlock()
	if s.CommunityGoals == nil {
		s.CommunityGoals = make(map[string]*CommunityGoal)
	}
	s.CommunityGoals[goal.ID] = goal
}

func (s *Streamer) DeleteGoal(id string) {
	s.sharedMu.Lock()
	defer s.sharedMu.Unlock()
	delete(s.CommunityGoals, id)
}

// Goal is the community goal of an ID, or nil.
func (s *Streamer) Goal(id string) *CommunityGoal {
	s.sharedMu.Lock()
	defer s.sharedMu.Unlock()
	return s.CommunityGoals[id]
}

// HasOpenGoal reports whether any community goal takes contributions.
func (s *Streamer) HasOpenGoal() bool {
	s.sharedMu.Lock()
	defer s.sharedMu.Unlock()
	for _, goal := range s.CommunityGoals {
		if goal.Open() {
			return true
		}
	}
	return false
}
