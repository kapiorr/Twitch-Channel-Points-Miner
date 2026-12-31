package dashboard

import (
	"net/http"
	"reflect"
	"testing"
)

func TestHistoryOf(t *testing.T) {
	alice := StreamerInfo{Name: "alice", Points: 1300}
	for _, tc := range []struct {
		name      string
		points    []Point
		previous  *Point
		wantStart int
		wantGain  int
	}{
		{"a balance known before the window", []Point{{T: 20, P: 1200}, {T: 30, P: 1300}}, &Point{T: 5, P: 1000}, 1000, 300},
		{"first recorded inside the window", []Point{{T: 20, P: 1200}, {T: 30, P: 1300}}, nil, 1200, 100},
		{"nothing recorded inside the window", nil, &Point{T: 5, P: 1000}, 1000, 0},
		{"nothing recorded at all", nil, nil, 1300, 0},
		{"a balance that fell", []Point{{T: 20, P: 400}}, &Point{T: 5, P: 1000}, 1000, -600},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := historyOf(alice, tc.points, tc.previous)
			if h.start != tc.wantStart || h.gain() != tc.wantGain {
				t.Errorf("start = %d, gain = %d, want %d, %d", h.start, h.gain(), tc.wantStart, tc.wantGain)
			}
		})
	}
}

func TestTotalSeries(t *testing.T) {
	for _, tc := range []struct {
		name      string
		histories []channelHistory
		want      []Point
	}{
		{"no streamers", nil, []Point{}},
		{"one streamer", []channelHistory{{start: 100, points: []Point{{T: 10, P: 110}, {T: 20, P: 90}}}}, []Point{{T: 10, P: 110}, {T: 20, P: 90}}},
		{
			"two streamers that change in turn",
			[]channelHistory{
				{start: 100, points: []Point{{T: 10, P: 110}, {T: 30, P: 150}}},
				{start: 1000, points: []Point{{T: 20, P: 1500}}},
			},
			[]Point{{T: 10, P: 1110}, {T: 20, P: 1610}, {T: 30, P: 1650}},
		},
		{
			"two streamers that change at the same moment are one sample",
			[]channelHistory{
				{start: 100, points: []Point{{T: 10, P: 110}}},
				{start: 1000, points: []Point{{T: 10, P: 990}}},
			},
			[]Point{{T: 10, P: 1100}},
		},
		{
			"a streamer with no samples still counts",
			[]channelHistory{
				{start: 100, points: []Point{{T: 10, P: 110}}},
				{start: 5000},
			},
			[]Point{{T: 10, P: 5110}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := totalSeries(tc.histories); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("totalSeries() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestOverviewOf(t *testing.T) {
	t.Run("streamers are listed by gain, then by name", func(t *testing.T) {
		span := window{name: "24h", since: 5, now: 100}
		histories := []channelHistory{
			{info: StreamerInfo{Name: "bob", Points: 500}, start: 500},
			{info: StreamerInfo{Name: "alice", Points: 1010, Online: true}, start: 1000, points: []Point{{T: 10, P: 1010}}},
			{info: StreamerInfo{Name: "carol", Points: 80}, start: 100, points: []Point{{T: 20, P: 80}}},
			{info: StreamerInfo{Name: "abe", Points: 7}, start: 7},
		}

		got := overviewOf(span, histories)

		wantChannels := []ChannelChange{
			{Name: "alice", Points: 1010, Gain: 10, Online: true},
			{Name: "abe", Points: 7},
			{Name: "bob", Points: 500},
			{Name: "carol", Points: 80, Gain: -20},
		}
		if !reflect.DeepEqual(got.Channels, wantChannels) {
			t.Errorf("channels = %+v, want %+v", got.Channels, wantChannels)
		}
		wantSeries := [][2]int64{{5, 1607}, {10, 1617}, {20, 1597}}
		if !reflect.DeepEqual(got.Series, wantSeries) {
			t.Errorf("series = %v, want %v", got.Series, wantSeries)
		}
		wantStats := seriesStats{Start: 1607, End: 1597, Gain: -10, Min: 1597, Max: 1617}
		if got.Stats != wantStats {
			t.Errorf("stats = %+v, want %+v", got.Stats, wantStats)
		}
	})
}

func TestGET_api_overview(t *testing.T) {
	t.Run("200: no streamers", func(t *testing.T) {
		own := startEmptyApp(t)

		req, _ := http.NewRequest(http.MethodGet, own.url+"/api/overview", nil)
		resp, body := send(t, req)

		if resp.StatusCode != http.StatusOK {
			t.Errorf("status = %d, want 200", resp.StatusCode)
		}
		want := `{"name":"","range":"24h","from":1699913600000,"to":1700000000000,"series":[],"events":[],` +
			`"events_truncated":false,"stats":{"start":0,"end":0,"gain":0,"min":0,"max":0},"channels":[]}`
		if got := string(body); got != want {
			t.Errorf("body = %s, want %s", got, want)
		}
	})

	t.Run("200: two streamers, one of them gaining", func(t *testing.T) {
		own := startEmptyApp(t)
		own.store.RecordPoint("alice", 1000, 0, "")
		own.clock.Set(t0 + minute)
		own.store.RecordPoint("alice", 1010, 10, "WATCH")
		own.clock.Set(t0 + 2*minute)
		own.store.RecordSnapshot("bob", 500, true)

		req, _ := http.NewRequest(http.MethodGet, own.url+"/api/overview?range=24h", nil)
		resp, body := send(t, req)

		if resp.StatusCode != http.StatusOK {
			t.Errorf("status = %d, want 200", resp.StatusCode)
		}
		want := `{"name":"","range":"24h","from":1699913720000,"to":1700000120000,` +
			`"series":[[1699913720000,1500],[1700000000000,1500],[1700000060000,1510],[1700000120000,1510]],` +
			`"events":[],"events_truncated":false,"stats":{"start":1500,"end":1510,"gain":10,"min":1500,"max":1510},` +
			`"channels":[{"name":"alice","points":1010,"gain":10,"online":false,"watching":false},{"name":"bob","points":500,"gain":0,"online":true,"watching":false}]}`
		if got := string(body); got != want {
			t.Errorf("body = %s, want %s", got, want)
		}
	})

	t.Run("400: a range that does not exist", func(t *testing.T) {
		own := startEmptyApp(t)

		req, _ := http.NewRequest(http.MethodGet, own.url+"/api/overview?range=1y", nil)
		resp, body := send(t, req)

		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", resp.StatusCode)
		}
		if got, want := string(body), "range must be one of 24h, 7d, 30d, all\n"; got != want {
			t.Errorf("body = %q, want %q", got, want)
		}
	})
}
