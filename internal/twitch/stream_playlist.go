package twitch

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/twitchapi"
)

// parseStreamPlaylist reads an HLS playlist fetched from address and returns the
// URLs it lists, each resolved against address. Only http and https entries with
// a host and no credentials are accepted.
func parseStreamPlaylist(address *url.URL, body io.Reader) ([]*url.URL, error) {
	scanner := bufio.NewScanner(body)
	var entries []*url.URL
	header := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if !header {
			if line != "#EXTM3U" {
				return nil, errors.New("invalid stream playlist")
			}
			header = true
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		entry, err := url.Parse(line)
		if err != nil {
			return nil, errors.New("invalid stream playlist entry")
		}
		entry = address.ResolveReference(entry)
		if (entry.Scheme != "http" && entry.Scheme != "https") || entry.Host == "" || entry.User != nil {
			return nil, errors.New("invalid stream playlist entry")
		}
		entries = append(entries, entry)
	}
	if scanner.Err() != nil || len(entries) == 0 {
		return nil, errors.New("unreadable or empty stream playlist")
	}
	return entries, nil
}

// sendWatchPlaylist plays a little of the stream the way a player does: it
// reads the playlist and asks for the segments in it.
func (t *Client) sendWatchPlaylist(streamer *domain.Streamer) error {
	masterURL := ""
	if streamer.Stream.PlaylistURL == "" {
		op := twitchapi.ClonePersistedOperation(twitchapi.GQLOperations.PlaybackAccessToken)
		op.Variables = map[string]interface{}{
			"isLive": true, "isVod": false, "login": streamer.Username,
			"platform": "web", "playerType": "site", "vodID": "",
		}
		var response struct {
			Data struct {
				Token *struct {
					Value     string `json:"value"`
					Signature string `json:"signature"`
				} `json:"streamPlaybackAccessToken"`
			} `json:"data"`
		}
		if err := t.PostGQLDecode(op, &response); err != nil {
			return err
		}
		token := response.Data.Token
		if token == nil || token.Value == "" || token.Signature == "" {
			return errors.New("stream playback token unavailable")
		}
		masterURL = "https://usher.ttvnw.net/api/channel/hls/" + url.PathEscape(streamer.Username) + ".m3u8?" +
			url.Values{"sig": {token.Signature}, "token": {token.Value}}.Encode()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if masterURL != "" {
		variants, err := t.readStreamPlaylist(ctx, masterURL)
		if err != nil {
			return err
		}
		selected := variants[len(variants)-1]
		if !strings.HasSuffix(selected.Path, ".m3u8") {
			return errors.New("invalid stream master playlist")
		}
		streamer.Stream.PlaylistURL = selected.String()
	}
	segments, err := t.readStreamPlaylist(ctx, streamer.Stream.PlaylistURL)
	if err != nil {
		streamer.Stream.PlaylistURL = ""
		return err
	}
	if err := t.requestSegments(t.anonymizer.Shown(streamer), segments); err != nil {
		streamer.Stream.PlaylistURL = ""
		return err
	}
	return nil
}

// segmentsTimeout bounds asking for all the segments of one playlist.
const segmentsTimeout = 10 * time.Second

// requestSegments asks for every segment, as a player fetches them. Drops
// advance by the video that is fetched, so the newest one alone is not enough.
// Only the headers are asked for, not the video. A connection too slow for the
// whole list still counts for the segments it got to.
func (t *Client) requestSegments(name string, segments []*url.URL) error {
	ctx, cancel := context.WithTimeout(context.Background(), segmentsTimeout)
	defer cancel()
	for i, segment := range segments {
		err := t.requestSegment(ctx, segment)
		if i > 0 && errors.Is(err, context.DeadlineExceeded) {
			t.debugf("Stream segments for %s: %d of %d fetched before the time ran out", name, i, len(segments))
			return nil
		}
		if err != nil {
			t.debugf("Stream segments for %s: %d of %d fetched, stopped at a failed one", name, i, len(segments))
			return err
		}
	}
	t.debugf("Stream segments for %s: %d of %d fetched", name, len(segments), len(segments))
	return nil
}

func (t *Client) requestSegment(ctx context.Context, segment *url.URL) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, segment.String(), nil)
	if err != nil {
		return errors.New("invalid stream segment URL")
	}
	req.Header.Set("User-Agent", t.userAgent)
	resp, err := t.client.Do(req)
	if err != nil {
		return fmt.Errorf("stream segment request failed: %w", causeWithoutURL(err))
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("stream segment returned status %d", resp.StatusCode)
	}
	return nil
}

// causeWithoutURL is why a request failed, without the address it was sent
// to: a stream's address names the channel and carries its access token.
func causeWithoutURL(err error) error {
	var failed *url.Error
	if errors.As(err, &failed) {
		return failed.Err
	}
	return err
}

func (t *Client) readStreamPlaylist(ctx context.Context, address string) ([]*url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errors.New("invalid stream playlist URL")
	}
	req.Header.Set("User-Agent", t.userAgent)
	req.Close = true
	resp, err := t.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("stream playlist request failed: %w", causeWithoutURL(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("stream playlist returned status %d", resp.StatusCode)
	}
	return parseStreamPlaylist(req.URL, resp.Body)
}
