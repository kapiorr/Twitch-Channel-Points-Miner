package pubsub

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
)

func TestClient_startWorkers(t *testing.T) {
	message := func(topic, payload string) []byte {
		return []byte(fmt.Sprintf(`{"type":"MESSAGE","data":{"topic":%q,"message":%q}}`, topic, payload))
	}

	t.Run("messages about one channel are handled in order", func(t *testing.T) {
		h := setup(world{streamers: []*domain.Streamer{{Username: "alice", ChannelID: "1"}}})
		var got, want []bool
		h.client.onPresence = func(_ *domain.Streamer, online bool, _ string) {
			if len(got)%7 == 0 {
				time.Sleep(time.Millisecond)
			}
			got = append(got, online)
		}
		messages := make(chan []byte, 200)
		for i := 0; i < 200; i++ {
			online := i%3 == 0
			want = append(want, online)
			kind := map[bool]string{true: "stream-up", false: "stream-down"}[online]
			messages <- message("video-playback-by-id.1", fmt.Sprintf(`{"type":%q}`, kind))
		}
		close(messages)

		h.client.startWorkers(messages, make(chan struct{})).Wait()

		if !reflect.DeepEqual(got, want) {
			t.Errorf("handled %v, want %v", got, want)
		}
	})

	t.Run("a slow channel does not hold up another", func(t *testing.T) {
		h := setup(world{streamers: []*domain.Streamer{{Username: "slow", ChannelID: "1"}, {Username: "fast", ChannelID: "2"}}})
		release, handled := make(chan struct{}), make(chan string, 2)
		h.client.onPresence = func(s *domain.Streamer, _ bool, _ string) {
			if s.Username == "slow" {
				<-release
			}
			handled <- s.Username
		}
		messages := make(chan []byte, 2)
		messages <- message("video-playback-by-id.1", `{"type":"stream-down"}`)
		messages <- message("video-playback-by-id.2", `{"type":"stream-down"}`)
		close(messages)

		workers := h.client.startWorkers(messages, make(chan struct{}))

		if first := within(t, handled); first != "fast" {
			t.Errorf("handled %q first, want fast", first)
		}
		close(release)
		workers.Wait()
	})
}
