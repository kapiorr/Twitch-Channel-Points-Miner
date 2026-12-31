package main

import (
	"os"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/domain"
	"github.com/kWAYTV/twitch-points-miner/internal/logging"
	"github.com/kWAYTV/twitch-points-miner/internal/miner"
	"github.com/kWAYTV/twitch-points-miner/internal/notify"
	"github.com/kWAYTV/twitch-points-miner/internal/stoppable"
)

func main() {
	// Loading the config moves to the data folder. A relative path among the
	// arguments is meant from here.
	startDir, _ := os.Getwd()
	cfg, configPath := loadConfig()
	if installedUpdate(cfg, startDir) {
		return
	}

	// One set of settings per pass. A session ends the program on Ctrl+C; the
	// pass ends only when config.json changed, to start again with the new
	// settings.
	watch := newConfigWatch(configPath)
	for {
		loggerSettings := loggerSettingsFrom(cfg)
		logger := logging.NewLogger(loggerSettings, cfg.Username)
		applyTimezoneOverride(cfg.Timezone, logger)

		reloaded := make(chan config, 1)
		restart := make(chan struct{})
		go func() {
			reloaded <- watch.next(logger, configPollInterval)
			close(restart)
		}()

		startDashboard(cfg.Dashboard, logger)
		queues := map[string]*notify.Queue{
			"telegram": startTelegram(cfg.Telegram),
			"matrix":   startMatrix(cfg.Matrix),
		}
		finish := func() { finishNotifying(logger, queues) }

		options := minerOptionsFrom(cfg, loggerSettings)
		options.Restart = restart
		options.BeforeExit = finish
		mine := func() error {
			session := miner.New(options, logger)
			if len(cfg.Streamers) > 0 {
				return session.Mine(cfg.Streamers)
			}
			return session.MineFollowers(domain.FollowersOrderDESC)
		}
		keepTrying(mine, logger, func(d time.Duration) bool { return stoppable.Wait(d, restart) })
		cfg = <-reloaded
		finish()
	}
}
