package auth

import "time"

// fakeClock is a clock that moves only when something sleeps on it.
type fakeClock struct {
	Time  time.Time
	Slept []time.Duration
	// Stops makes the next wait end early, as when the session is over.
	Stops bool
}

func (c *fakeClock) Now() time.Time {
	return c.Time
}

func (c *fakeClock) Wait(d time.Duration) (stopped bool) {
	c.Slept = append(c.Slept, d)
	c.Time = c.Time.Add(d)
	return c.Stops
}
