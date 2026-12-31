package main

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/kWAYTV/twitch-points-miner/internal/notify"
)

// chatID accepts a JSON number (123456789, -1001234567890) or string ("@channel").
type chatID string

func (c *chatID) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if bytes.Equal(data, []byte("null")) {
		*c = ""
		return nil
	}
	if len(data) > 0 && data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*c = chatID(strings.TrimSpace(s))
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(data, &n); err != nil {
		return err
	}
	*c = chatID(n.String())
	return nil
}

type telegramConfig struct {
	ChatID chatID   `json:"chat_id"`
	Token  string   `json:"token"`
	Events []string `json:"events"`
	Silent bool     `json:"silent"`
}

func defaultTelegramConfig() map[string]interface{} {
	return map[string]interface{}{
		"chat_id": "",
		"token":   "",
		"events":  []interface{}{},
		"silent":  false,
	}
}

func (c telegramConfig) settings() notify.TelegramSettings {
	return notify.TelegramSettings{
		ChatID:              string(c.ChatID),
		Token:               c.Token,
		Events:              c.Events,
		DisableNotification: c.Silent,
	}
}

// startTelegram sends logged events to Telegram when a chat and token are configured.
func startTelegram(cfg telegramConfig) *notify.Queue {
	notifier := notify.NewTelegramNotifier(cfg.settings())
	if notifier == nil {
		return nil
	}
	return startNotifying("telegram", notifier)
}
