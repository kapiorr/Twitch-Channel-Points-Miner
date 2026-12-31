package twitch

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

func TestParseStreamPlaylist(t *testing.T) {
	tests := []struct {
		name    string
		address string
		body    string
		want    []string
		wantErr string
	}{
		{
			name:    "a master playlist of two variants",
			address: "https://usher.example/api/channel/hls/streamer.m3u8?sig=s",
			body:    "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1000000\nhttps://video.example/high.m3u8\n#EXT-X-STREAM-INF:BANDWIDTH=64000\nhttps://video.example/low.m3u8\n",
			want:    []string{"https://video.example/high.m3u8", "https://video.example/low.m3u8"},
			wantErr: "<nil>",
		},
		{
			name:    "segments named by file",
			address: "https://video.example/media/playlist.m3u8",
			body:    "#EXTM3U\n#EXTINF:2.0,\none.ts\n#EXTINF:2.0,\ntwo.ts\n#EXT-X-ENDLIST\n",
			want:    []string{"https://video.example/media/one.ts", "https://video.example/media/two.ts"},
			wantErr: "<nil>",
		},
		{
			name:    "a segment named by path",
			address: "https://video.example/media/playlist.m3u8",
			body:    "#EXTM3U\n/other/one.ts\n",
			want:    []string{"https://video.example/other/one.ts"},
			wantErr: "<nil>",
		},
		{
			name:    "a segment on plain http",
			address: "https://video.example/media/playlist.m3u8",
			body:    "#EXTM3U\nhttp://plain.example/one.ts\n",
			want:    []string{"http://plain.example/one.ts"},
			wantErr: "<nil>",
		},
		{
			name:    "blank lines, padding and Windows line ends",
			address: "https://video.example/media/playlist.m3u8",
			body:    "\r\n  #EXTM3U\r\n\r\n  one.ts  \r\n",
			want:    []string{"https://video.example/media/one.ts"},
			wantErr: "<nil>",
		},
		{
			name:    "no line end after the last segment",
			address: "https://video.example/media/playlist.m3u8",
			body:    "#EXTM3U\none.ts",
			want:    []string{"https://video.example/media/one.ts"},
			wantErr: "<nil>",
		},
		{
			name:    "a segment name outside ASCII",
			address: "https://video.example/media/playlist.m3u8",
			body:    "#EXTM3U\nséance.ts\n",
			want:    []string{"https://video.example/media/s%C3%A9ance.ts"},
			wantErr: "<nil>",
		},
		{
			name:    "no header",
			address: "https://video.example/media/playlist.m3u8",
			body:    "one.ts\n",
			wantErr: "invalid stream playlist",
		},
		{
			name:    "a header in lower case",
			address: "https://video.example/media/playlist.m3u8",
			body:    "#extm3u\none.ts\n",
			wantErr: "invalid stream playlist",
		},
		{
			name:    "a header and nothing else",
			address: "https://video.example/media/playlist.m3u8",
			body:    "#EXTM3U\n#EXT-X-ENDLIST\n",
			wantErr: "unreadable or empty stream playlist",
		},
		{
			name:    "an empty body",
			address: "https://video.example/media/playlist.m3u8",
			body:    "",
			wantErr: "unreadable or empty stream playlist",
		},
		{
			name:    "a line longer than the scanner reads",
			address: "https://video.example/media/playlist.m3u8",
			body:    "#EXTM3U\none.ts\n" + strings.Repeat("a", 70000) + "\n",
			wantErr: "unreadable or empty stream playlist",
		},
		{
			name:    "a segment that is not a URL",
			address: "https://video.example/media/playlist.m3u8",
			body:    "#EXTM3U\nhttp://[::1\n",
			wantErr: "invalid stream playlist entry",
		},
		{
			name:    "a segment on ftp",
			address: "https://video.example/media/playlist.m3u8",
			body:    "#EXTM3U\nftp://video.example/one.ts\n",
			wantErr: "invalid stream playlist entry",
		},
		{
			name:    "a segment with no host",
			address: "https://video.example/media/playlist.m3u8",
			body:    "#EXTM3U\nhttps:///one.ts\n",
			wantErr: "invalid stream playlist entry",
		},
		{
			name:    "a segment with credentials",
			address: "https://video.example/media/playlist.m3u8",
			body:    "#EXTM3U\nhttps://user:secret@video.example/one.ts\n",
			wantErr: "invalid stream playlist entry",
		},
		{
			name:    "a bad segment after a good one",
			address: "https://video.example/media/playlist.m3u8",
			body:    "#EXTM3U\none.ts\nftp://video.example/two.ts\n",
			wantErr: "invalid stream playlist entry",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			address, err := url.Parse(tt.address)
			if err != nil {
				t.Fatalf("address %q: %v", tt.address, err)
			}

			entries, err := parseStreamPlaylist(address, strings.NewReader(tt.body))

			var got []string
			for _, entry := range entries {
				got = append(got, entry.String())
			}
			if !equal(got, tt.want) || errorText(err) != tt.wantErr {
				t.Errorf("parseStreamPlaylist(%q, %.60q) = %q, %v, want %q, %s", tt.address, tt.body, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

// A stream that can't be watched segment by segment is logged, and the minute is
// still reported.
func TestClient_SendMinuteWatched_Playlist(t *testing.T) {
	tracked := []spadePost{{URL: "https://spade.example/track", Events: minuteWatchedEvents}}

	t.Run("a segment answering 503", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		fake.twitch.serve(newestSegment, code(503, ""))
		streamer := newWatchedStreamer()

		err := client.SendMinuteWatched(streamer)

		if err != nil {
			t.Fatalf("SendMinuteWatched error = %v, want none", err)
		}
		if want := []string{"error: minute watch Streamer: stream segment returned status 503"}; !equal(fake.logger.Lines, want) {
			t.Errorf("logged %q, want %q", fake.logger.Lines, want)
		}
		if want := allSegments; !equal(fake.twitch.Watched, want) {
			t.Errorf("segments asked for = %v, want %v", fake.twitch.Watched, want)
		}
		if streamer.Stream.PlaylistURL != "" {
			t.Errorf("playlist URL = %q, want it forgotten", streamer.Stream.PlaylistURL)
		}
		if !equal(fake.twitch.Tracked, tracked) {
			t.Errorf("events tracked = %v, want %v", fake.twitch.Tracked, tracked)
		}
	})

	t.Run("a segment answering 503, anonymized", func(t *testing.T) {
		client, fake := setupAnonymized(t)
		serveLiveStream(fake.twitch)
		fake.twitch.serve(newestSegment, code(503, ""))

		err := client.SendMinuteWatched(newWatchedStreamer())

		if err != nil {
			t.Fatalf("SendMinuteWatched error = %v, want none", err)
		}
		if want := []string{"error: minute watch Streamer1: stream segment returned status 503"}; !equal(fake.logger.Lines, want) {
			t.Errorf("logged %q, want %q", fake.logger.Lines, want)
		}
	})

	t.Run("a segment down", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		fake.twitch.serve(newestSegment, down("connection refused"))
		streamer := newWatchedStreamer()

		err := client.SendMinuteWatched(streamer)

		if err != nil {
			t.Fatalf("SendMinuteWatched error = %v, want none", err)
		}
		if want := []string{"error: minute watch Streamer: stream segment request failed: connection refused"}; !equal(fake.logger.Lines, want) {
			t.Errorf("logged %q, want %q", fake.logger.Lines, want)
		}
		if streamer.Stream.PlaylistURL != "" {
			t.Errorf("playlist URL = %q, want it forgotten", streamer.Stream.PlaylistURL)
		}
		if !equal(fake.twitch.Tracked, tracked) {
			t.Errorf("events tracked = %v, want %v", fake.twitch.Tracked, tracked)
		}
	})

	t.Run("a segment down for a second minute", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		fake.twitch.serve(newestSegment, down("connection refused"))
		streamer := newWatchedStreamer()
		if err := client.SendMinuteWatched(streamer); err != nil {
			t.Fatalf("first SendMinuteWatched error = %v, want none", err)
		}

		err := client.SendMinuteWatched(streamer)

		if err != nil {
			t.Fatalf("SendMinuteWatched error = %v, want none", err)
		}
		if want := []string{"error: minute watch Streamer: stream segment request failed: connection refused"}; !equal(fake.logger.Lines, want) {
			t.Errorf("logged %q, want the failure once: %q", fake.logger.Lines, want)
		}
	})

	t.Run("a segment down again after a minute that worked", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		streamer := newWatchedStreamer()
		fake.twitch.serve(newestSegment, down("connection refused"))
		if err := client.SendMinuteWatched(streamer); err != nil {
			t.Fatalf("first SendMinuteWatched error = %v, want none", err)
		}
		fake.twitch.serve(newestSegment, code(200, ""))
		if err := client.SendMinuteWatched(streamer); err != nil {
			t.Fatalf("second SendMinuteWatched error = %v, want none", err)
		}
		fake.twitch.serve(newestSegment, down("connection refused"))

		err := client.SendMinuteWatched(streamer)

		if err != nil {
			t.Fatalf("SendMinuteWatched error = %v, want none", err)
		}
		want := []string{
			"error: minute watch Streamer: stream segment request failed: connection refused",
			"error: minute watch Streamer: stream segment request failed: connection refused",
		}
		if !equal(fake.logger.Lines, want) {
			t.Errorf("logged %q, want %q", fake.logger.Lines, want)
		}
	})

	t.Run("the first segment down", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		fake.twitch.serve(firstSegment, down("connection refused"))

		err := client.SendMinuteWatched(newWatchedStreamer())

		if err != nil {
			t.Fatalf("SendMinuteWatched error = %v, want none", err)
		}
		if want := allSegments[:1]; !equal(fake.twitch.Watched, want) {
			t.Errorf("segments asked for = %v, want %v", fake.twitch.Watched, want)
		}
	})

	t.Run("a second minute", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		streamer := newWatchedStreamer()
		_ = client.SendMinuteWatched(streamer)

		_ = client.SendMinuteWatched(streamer)

		if want := append(append([]string{}, allSegments...), allSegments...); !equal(fake.twitch.Watched, want) {
			t.Errorf("segments asked for = %v, want %v", fake.twitch.Watched, want)
		}
	})

	// A slow connection gets through part of the list, which is no failure.
	t.Run("time running out after the first segment", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		fake.twitch.serve(secondSegment, reply{err: context.DeadlineExceeded})
		streamer := newWatchedStreamer()

		_ = client.SendMinuteWatched(streamer)

		if len(fake.logger.Lines) != 0 {
			t.Errorf("logged %q, want nothing", fake.logger.Lines)
		}
		if streamer.Stream.PlaylistURL == "" {
			t.Error("the playlist URL was forgotten, want it kept")
		}
	})

	t.Run("time running out on the first segment", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		fake.twitch.serve(firstSegment, reply{err: context.DeadlineExceeded})

		_ = client.SendMinuteWatched(newWatchedStreamer())

		if want := []string{"error: minute watch Streamer: stream segment request failed: context deadline exceeded"}; !equal(fake.logger.Lines, want) {
			t.Errorf("logged %q, want %q", fake.logger.Lines, want)
		}
	})

	t.Run("playback token down", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		fake.twitch.answer("PlaybackAccessToken", playbackVariables, down("connection refused"))

		err := client.SendMinuteWatched(newWatchedStreamer())

		if err != nil {
			t.Fatalf("SendMinuteWatched error = %v, want none", err)
		}
		if want := []string{`error: minute watch Streamer: Post "https://gql.twitch.tv/gql": connection refused`}; !equal(fake.logger.Lines, want) {
			t.Errorf("logged %q, want %q", fake.logger.Lines, want)
		}
		if !equal(fake.twitch.Tracked, tracked) {
			t.Errorf("events tracked = %v, want %v", fake.twitch.Tracked, tracked)
		}
	})

	t.Run("no playback token", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		fake.twitch.answer("PlaybackAccessToken", playbackVariables, ok(`{"data":{"streamPlaybackAccessToken":null}}`))

		err := client.SendMinuteWatched(newWatchedStreamer())

		if err != nil {
			t.Fatalf("SendMinuteWatched error = %v, want none", err)
		}
		if want := []string{"error: minute watch Streamer: stream playback token unavailable"}; !equal(fake.logger.Lines, want) {
			t.Errorf("logged %q, want %q", fake.logger.Lines, want)
		}
	})

	t.Run("a playback token with no signature", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		fake.twitch.answer("PlaybackAccessToken", playbackVariables, ok(`{"data":{"streamPlaybackAccessToken":{"value":"token+&=","signature":""}}}`))

		err := client.SendMinuteWatched(newWatchedStreamer())

		if err != nil {
			t.Fatalf("SendMinuteWatched error = %v, want none", err)
		}
		if want := []string{"error: minute watch Streamer: stream playback token unavailable"}; !equal(fake.logger.Lines, want) {
			t.Errorf("logged %q, want %q", fake.logger.Lines, want)
		}
	})

	t.Run("master playlist down", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		fake.twitch.serve(masterPlaylist, down("connection refused"))

		err := client.SendMinuteWatched(newWatchedStreamer())

		if err != nil {
			t.Fatalf("SendMinuteWatched error = %v, want none", err)
		}
		if want := []string{"error: minute watch Streamer: stream playlist request failed: connection refused"}; !equal(fake.logger.Lines, want) {
			t.Errorf("logged %q, want %q", fake.logger.Lines, want)
		}
	})

	t.Run("master playlist answering 403", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		fake.twitch.serve(masterPlaylist, code(403, ""))

		err := client.SendMinuteWatched(newWatchedStreamer())

		if err != nil {
			t.Fatalf("SendMinuteWatched error = %v, want none", err)
		}
		if want := []string{"error: minute watch Streamer: stream playlist returned status 403"}; !equal(fake.logger.Lines, want) {
			t.Errorf("logged %q, want %q", fake.logger.Lines, want)
		}
	})

	t.Run("a master playlist whose last variant is not a playlist", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		fake.twitch.serve(masterPlaylist, ok("#EXTM3U\nhttps://video.example/media/playlist.m3u8\nhttps://video.example/low.ts\n"))
		streamer := newWatchedStreamer()

		err := client.SendMinuteWatched(streamer)

		if err != nil {
			t.Fatalf("SendMinuteWatched error = %v, want none", err)
		}
		if want := []string{"error: minute watch Streamer: invalid stream master playlist"}; !equal(fake.logger.Lines, want) {
			t.Errorf("logged %q, want %q", fake.logger.Lines, want)
		}
		if streamer.Stream.PlaylistURL != "" {
			t.Errorf("playlist URL = %q, want none", streamer.Stream.PlaylistURL)
		}
	})

	t.Run("media playlist answering 404", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		fake.twitch.serve(mediaPlaylist, code(404, ""))
		streamer := newWatchedStreamer()

		err := client.SendMinuteWatched(streamer)

		if err != nil {
			t.Fatalf("SendMinuteWatched error = %v, want none", err)
		}
		if want := []string{"error: minute watch Streamer: stream playlist returned status 404"}; !equal(fake.logger.Lines, want) {
			t.Errorf("logged %q, want %q", fake.logger.Lines, want)
		}
		if streamer.Stream.PlaylistURL != "" {
			t.Errorf("playlist URL = %q, want it forgotten", streamer.Stream.PlaylistURL)
		}
	})

	t.Run("a media playlist that is not a playlist", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		fake.twitch.serve(mediaPlaylist, ok("<html>"))

		err := client.SendMinuteWatched(newWatchedStreamer())

		if err != nil {
			t.Fatalf("SendMinuteWatched error = %v, want none", err)
		}
		if want := []string{"error: minute watch Streamer: invalid stream playlist"}; !equal(fake.logger.Lines, want) {
			t.Errorf("logged %q, want %q", fake.logger.Lines, want)
		}
	})

	t.Run("a known playlist URL that is not a URL", func(t *testing.T) {
		client, fake := setup(t)
		serveLiveStream(fake.twitch)
		streamer := newWatchedStreamer()
		streamer.Stream.PlaylistURL = "http://[::1"

		err := client.SendMinuteWatched(streamer)

		if err != nil {
			t.Fatalf("SendMinuteWatched error = %v, want none", err)
		}
		if want := []string{"error: minute watch Streamer: invalid stream playlist URL"}; !equal(fake.logger.Lines, want) {
			t.Errorf("logged %q, want %q", fake.logger.Lines, want)
		}
	})
}

func TestClient_SendMinuteWatched_segmentDebugLines(t *testing.T) {
	for _, tc := range []struct {
		name  string
		serve func(*fakeTwitch)
		want  string
	}{
		{"all fetched", func(*fakeTwitch) {}, "debug: Stream segments for Streamer: 3 of 3 fetched"},
		{"a failed one", func(f *fakeTwitch) { f.serve(secondSegment, code(403, "")) }, "debug: Stream segments for Streamer: 1 of 3 fetched, stopped at a failed one"},
		{"out of time", func(f *fakeTwitch) { f.serve(secondSegment, reply{err: context.DeadlineExceeded}) }, "debug: Stream segments for Streamer: 1 of 3 fetched before the time ran out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, fake := setup(t)
			fake.logger.Debug = true
			serveLiveStream(fake.twitch)
			tc.serve(fake.twitch)

			_ = client.SendMinuteWatched(newWatchedStreamer())

			found := false
			for _, line := range fake.logger.Lines {
				found = found || line == tc.want
			}
			if !found {
				t.Errorf("logged %q, want a line %q", fake.logger.Lines, tc.want)
			}
		})
	}
}
