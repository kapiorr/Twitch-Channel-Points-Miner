package notify

import (
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/kWAYTV/twitch-points-miner/internal/events"
)

// Telegram Bot API: https://core.telegram.org/bots/api#sendmessage
const (
	telegramAPIBase    = "https://api.telegram.org"
	telegramTextLimit  = 4096 // sendMessage accepts 1-4096 characters
	telegramNoPreviews = `{"is_disabled":true}`
)

type TelegramSettings struct {
	ChatID              string   `json:"chat_id"`
	Token               string   `json:"token"`
	Events              []string `json:"events"`
	DisableNotification bool     `json:"disable_notification"`
}

// TelegramNotifier sends selected log events to a Telegram chat through a bot.
type TelegramNotifier struct {
	endpoint            string
	chatID              string
	events              map[events.Event]struct{}
	disableNotification bool
	delivery            *delivery
}

// NewTelegramNotifier returns nil unless both chat_id and token are set.
func NewTelegramNotifier(settings TelegramSettings) *TelegramNotifier {
	return newTelegramNotifier(settings, telegramAPIBase, log.Printf)
}

func newTelegramNotifier(settings TelegramSettings, apiBase string, logf func(format string, args ...any)) *TelegramNotifier {
	chatID := strings.TrimSpace(settings.ChatID)
	token := strings.TrimSpace(settings.Token)
	if chatID == "" || token == "" {
		return nil
	}
	return &TelegramNotifier{
		endpoint:            apiBase + "/bot" + token + "/sendMessage",
		chatID:              chatID,
		events:              selectedEvents(settings.Events),
		disableNotification: settings.DisableNotification,
		delivery:            newDelivery("telegram", telegramFailure, logf),
	}
}

// Wants reports whether the event is one to send. An empty events list wants
// every event except the noisy ones (watch ticks, drop progress, bet-filter
// skips); "*" or "ALL" wants those too.
func (t *TelegramNotifier) Wants(event events.Event) bool {
	return t != nil && wantsEvent(t.events, event)
}

// Send posts the message if the event is wanted. Failures never interrupt the miner.
func (t *TelegramNotifier) Send(message Message, event events.Event) {
	if !t.Wants(event) {
		return
	}
	text := formatTelegram(event, message)
	if text == "" {
		return
	}
	payload := url.Values{
		"chat_id":              []string{t.chatID},
		"text":                 []string{text},
		"parse_mode":           []string{"HTML"},
		"disable_notification": []string{strconv.FormatBool(t.disableNotification)},
		"link_preview_options": []string{telegramNoPreviews},
	}
	t.delivery.deliver(func() (*http.Request, error) {
		req, err := http.NewRequest(http.MethodPost, t.endpoint, strings.NewReader(payload.Encode()))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return req, nil
	})
}

// telegramFailure words why Telegram refused a message: the description in its
// answer, or the HTTP status when it gave none.
func telegramFailure(status string, body []byte) string {
	return statedFailure(status, body, "description")
}

// formatTelegram renders a message for parse_mode HTML, where a line ends with
// a newline.
func formatTelegram(event events.Event, message Message) string {
	return htmlMessage(event, message, "\n", telegramTextLimit)
}
