package dashboard

import "sort"

// ChannelChange is how one streamer's balance moved within a window.
type ChannelChange struct {
	Name     string `json:"name"`
	Points   int    `json:"points"`
	Gain     int    `json:"gain"`
	Online   bool   `json:"online"`
	Watching bool   `json:"watching"`
}

// overviewResponse is every streamer taken together: the total balance over
// time, in the shape one streamer's history has, and each streamer's share.
type overviewResponse struct {
	streamerResponse
	Channels []ChannelChange `json:"channels"`
}

// channelHistory is one streamer's balance over a window: where it stood when
// the window opened, and every sample since.
type channelHistory struct {
	info   StreamerInfo
	start  int
	points []Point
}

// historyOf works out where a streamer's balance stood when the window
// opened. previous is the last sample before it. A streamer first recorded
// inside the window starts from that first sample: the balance was there
// before the miner saw it, so it does not count as a gain.
func historyOf(info StreamerInfo, points []Point, previous *Point) channelHistory {
	h := channelHistory{info: info, start: info.Points, points: points}
	switch {
	case previous != nil:
		h.start = previous.P
	case len(points) > 0:
		h.start = points[0].P
	}
	return h
}

// gain is how far the balance moved inside the window.
func (h channelHistory) gain() int {
	if len(h.points) == 0 {
		return 0
	}
	return h.points[len(h.points)-1].P - h.start
}

// totalSeries adds the histories up into one balance over time: a sample for
// every moment any streamer's balance changed, holding the sum of them all.
func totalSeries(histories []channelHistory) []Point {
	type change struct {
		t       int64
		channel int
		p       int
	}
	var changes []change
	total := 0
	current := make([]int, len(histories))
	for i, h := range histories {
		total += h.start
		current[i] = h.start
		for _, p := range h.points {
			changes = append(changes, change{p.T, i, p.P})
		}
	}
	sort.SliceStable(changes, func(i, j int) bool { return changes[i].t < changes[j].t })
	series := make([]Point, 0, len(changes))
	for _, c := range changes {
		total += c.p - current[c.channel]
		current[c.channel] = c.p
		if n := len(series); n > 0 && series[n-1].T == c.t {
			series[n-1].P = total
			continue
		}
		series = append(series, Point{T: c.t, P: total})
	}
	return series
}

// overviewOf builds the response for all streamers and one window. The
// streamers are listed by how much they gained, the most first.
func overviewOf(span window, histories []channelHistory) overviewResponse {
	start := 0
	channels := make([]ChannelChange, 0, len(histories))
	for _, h := range histories {
		start += h.start
		channels = append(channels, ChannelChange{Name: h.info.Name, Points: h.info.Points, Gain: h.gain(), Online: h.info.Online, Watching: h.info.Watching})
	}
	sort.SliceStable(channels, func(i, j int) bool {
		if channels[i].Gain != channels[j].Gain {
			return channels[i].Gain > channels[j].Gain
		}
		return channels[i].Name < channels[j].Name
	})
	var opening *Point
	if span.since > 0 && len(histories) > 0 {
		opening = &Point{P: start}
	}
	return overviewResponse{
		streamerResponse: streamerHistory("", span, totalSeries(histories), opening, nil),
		Channels:         channels,
	}
}
