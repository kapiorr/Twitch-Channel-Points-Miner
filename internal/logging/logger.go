package logging

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/events"
	"github.com/kWAYTV/twitch-points-miner/internal/notify"
)

type LoggerSettings struct {
	Save          bool                   `json:"save"`
	Emoji         bool                   `json:"emoji"`
	ShowSeconds   bool                   `json:"show_seconds"`
	ShowUsername  bool                   `json:"show_username"`
	Debug         bool                   `json:"debug"`
	DebugDeep     bool                   `json:"debug_deep"`
	AnonymizeLogs bool                   `json:"anonymize_logs"`
	Discord       notify.DiscordSettings `json:"discord"`
}

type Logger struct {
	base     *log.Logger
	settings LoggerSettings
	username string
	discord  *notify.Queue
	now      func() time.Time
	// file is the open log file, nil when there is none.
	file io.Closer
}

// NewLogger returns a logger that writes to the console and, when settings.Save
// is on, to a file named after the user in the "log" directory.
func NewLogger(settings LoggerSettings, username string) *Logger {
	return newLogger(os.Stdout, "log", settings, username, time.Now)
}

// notifyLimit is how long closing waits for Discord messages still to be sent.
const notifyLimit = 3 * time.Second

// Close sends the Discord messages still waiting and closes the log file.
// Whatever is logged after it only reaches the console.
func (l *Logger) Close() {
	l.discord.Close(notifyLimit)
	if l.file != nil {
		_ = l.file.Close()
	}
}

// NewLoggerTo returns a logger that writes to output only, without a log file.
// It is given no account, so its lines never carry a login.
func NewLoggerTo(output io.Writer, settings LoggerSettings) *Logger {
	return newLoggerTo(output, settings, "", time.Now)
}

func newLogger(console io.Writer, logDir string, settings LoggerSettings, username string, now func() time.Time) *Logger {
	output := console
	var file io.Closer
	if settings.Save {
		if err := os.MkdirAll(logDir, 0o755); err == nil {
			logPath := filepath.Join(logDir, logFileName(username, settings.AnonymizeLogs))
			f, err := openRotatingFile(logPath, maxLogFileSize)
			if err == nil {
				file = f
				output = dualWriter{
					console: console,
					file:    f,
				}
			}
		}
	}
	logger := newLoggerTo(output, settings, username, now)
	logger.file = file
	return logger
}

func newLoggerTo(output io.Writer, settings LoggerSettings, username string, now func() time.Time) *Logger {
	logger := &Logger{
		base:     log.New(output, "", 0),
		settings: settings,
		username: username,
		now:      now,
	}
	if webhook := notify.NewDiscordWebhook(settings.Discord); webhook != nil {
		logger.discord = notify.NewQueue("discord", webhook)
	}
	return logger
}

func (l *Logger) log(level, emoji, format string, args ...interface{}) {
	l.logEvent(level, emoji, "", format, args...)
}

func (l *Logger) logEvent(level, emoji string, event events.Event, format string, args ...interface{}) {
	if !levelEnabled(level, l.settings) {
		return
	}
	message := fmt.Sprintf(format, args...)
	if event != "" {
		// The console keeps the full line. Discord and every subscriber get the
		// event described from the account's side, taken before the line gets its
		// time and login.
		described := notify.Describe(message)
		l.discord.Send(described, event)
		publish(event, described)
	}
	l.base.Print(consoleLine(l.settings, l.username, level, emojiFor(emoji, event), message, l.now()))
}

func (l *Logger) Printf(format string, args ...interface{}) {
	l.log("INFO", "", format, args...)
}

func (l *Logger) Println(v ...interface{}) {
	l.log("INFO", "", "%s", strings.TrimSuffix(fmt.Sprintln(v...), "\n"))
}

func (l *Logger) Errorf(format string, args ...interface{}) {
	l.log("ERROR", "", format, args...)
}

func (l *Logger) EmojiPrintf(emoji, format string, args ...interface{}) {
	l.log("INFO", emoji, format, args...)
}

func (l *Logger) Eventf(event events.Event, format string, args ...interface{}) {
	l.logEvent("INFO", "", event, format, args...)
}

func (l *Logger) EmojiEventf(emoji string, event events.Event, format string, args ...interface{}) {
	l.logEvent("INFO", emoji, event, format, args...)
}

func (l *Logger) ErrorEventf(event events.Event, format string, args ...interface{}) {
	l.logEvent("ERROR", "", event, format, args...)
}

func (l *Logger) Debugf(format string, args ...interface{}) {
	l.log("DEBUG", "", format, args...)
}

func (l *Logger) DebugEnabled() bool {
	return l.settings.Debug
}

func (l *Logger) DeepDebugf(format string, args ...interface{}) {
	l.log("DEEP", "", format, args...)
}

func (l *Logger) DeepDebugEnabled() bool {
	return l.settings.Debug && l.settings.DebugDeep
}
