package notify

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"github.com/kWAYTV/twitch-points-miner/internal/events"
	"github.com/kWAYTV/twitch-points-miner/internal/project"
)

// markdownEscaper neutralises Discord's formatting characters, so a streamer
// called d0cc_tv or a chat message with asterisks is shown as written, and
// nobody in a chat can hide where a link goes.
var markdownEscaper = strings.NewReplacer(
	`\`, `\\`,
	`*`, `\*`,
	`_`, `\_`,
	`~`, `\~`,
	"`", "\\`",
	`|`, `\|`,
	`>`, `\>`,
	`[`, `\[`,
	`]`, `\]`,
)

type DiscordSettings struct {
	WebhookAPI string   `json:"webhook_api"`
	Events     []string `json:"events"`
}

type DiscordWebhook struct {
	webhookAPI string
	events     map[events.Event]struct{}
	delivery   *delivery
}

// NewDiscordWebhook returns nil unless the webhook URL is set.
func NewDiscordWebhook(settings DiscordSettings) *DiscordWebhook {
	return newDiscordWebhook(settings, log.Printf)
}

func newDiscordWebhook(settings DiscordSettings, logf func(format string, args ...any)) *DiscordWebhook {
	webhookAPI := strings.TrimSpace(settings.WebhookAPI)
	if webhookAPI == "" {
		return nil
	}
	return &DiscordWebhook{
		webhookAPI: webhookAPI,
		events:     selectedEvents(settings.Events),
		delivery:   newDelivery("discord", discordFailure, logf),
	}
}

type discordEmbed struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Color       int    `json:"color"`
}

type discordPayload struct {
	Username  string         `json:"username"`
	AvatarURL string         `json:"avatar_url"`
	Embeds    []discordEmbed `json:"embeds"`
}

// Wants reports whether the event is one to send. An empty events list wants
// every event except the noisy ones (watch ticks, drop progress, bet-filter
// skips); "*" or "ALL" wants those too.
func (d *DiscordWebhook) Wants(event events.Event) bool {
	return d != nil && wantsEvent(d.events, event)
}

// Send posts the message as an embed if the event is wanted: the headline is
// the title and the details are the description. Failures never interrupt the
// miner; the webhook URL (it contains a secret) is never logged.
func (d *DiscordWebhook) Send(message Message, event events.Event) {
	if !d.Wants(event) {
		return
	}
	raw, err := json.Marshal(discordPayload{
		Username:  project.Name,
		AvatarURL: project.AvatarURL,
		Embeds:    []discordEmbed{discordEmbedFor(event, message)},
	})
	if err != nil {
		return
	}
	d.delivery.deliver(func() (*http.Request, error) {
		req, err := http.NewRequest(http.MethodPost, d.webhookAPI, bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		return req, nil
	})
}

// discordEmbedFor renders a message as an embed: the polarity glyph and the
// headline as the title, the details on one line as the description.
func discordEmbedFor(event events.Event, message Message) discordEmbed {
	return discordEmbed{
		Title:       limitRunes(eventGlyphPrefix(event)+escapeMarkdown(headlineOf(event, message)), headlineLimit),
		Description: limitRunes(escapeMarkdown(strings.Join(message.Details, detailSeparator)), 4096),
		Color:       eventColor(event),
	}
}

// discordFailure words why Discord refused a message: the start of its answer,
// or the HTTP status when the answer is empty.
func discordFailure(status string, answer []byte) string {
	if reason := strings.TrimSpace(string(answer[:min(len(answer), 180)])); reason != "" {
		return reason
	}
	return status
}

func escapeMarkdown(s string) string {
	return markdownEscaper.Replace(s)
}
