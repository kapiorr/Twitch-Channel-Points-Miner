package main

import (
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/kWAYTV/twitch-points-miner/internal/dashboard"
	"github.com/kWAYTV/twitch-points-miner/internal/logging"
	"github.com/kWAYTV/twitch-points-miner/internal/miner"
)

type dashboardConfig struct {
	Enabled bool   `json:"enabled"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
	// AllowedHosts are names the dashboard may be opened under besides IP
	// addresses and names of the local network.
	AllowedHosts []string `json:"allowed_hosts"`
}

func defaultDashboardConfig() map[string]interface{} {
	return map[string]interface{}{
		"enabled":       true,
		"host":          "127.0.0.1",
		"port":          5000,
		"allowed_hosts": []interface{}{},
	}
}

// dashboardAddrOverride is the listen address the environment asks for:
// TCPM_DASHBOARD_ADDR, or TCPM_ANALYTICS_ADDR, its older name.
func dashboardAddrOverride(getenv func(string) string) string {
	if addr := strings.TrimSpace(getenv("TCPM_DASHBOARD_ADDR")); addr != "" {
		return addr
	}
	return strings.TrimSpace(getenv("TCPM_ANALYTICS_ADDR"))
}

// dashboardAddr resolves the dashboard listen address. override comes from
// the environment and wins over the config when it is set.
func dashboardAddr(cfg dashboardConfig, override string) string {
	if raw := strings.TrimSpace(override); raw != "" {
		return raw
	}
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	port := cfg.Port
	if port <= 0 {
		port = 5000
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

// servedDashboard is the dashboard that is being served, if any. It is kept
// across a config reload, so the page stays up unless its own settings changed.
var servedDashboard struct {
	addr  string
	hosts []string
	stop  func()
	// logger is the current session's.
	logger atomic.Pointer[logging.Logger]
}

// startDashboard wires the history store into the miner and serves the
// dashboard in the background. Data lives in ./analytics of the data directory.
// Called again after a config reload, it leaves a dashboard with the same
// settings running, and otherwise stops it before starting the new one.
func startDashboard(cfg dashboardConfig, logger *logging.Logger) {
	addr := dashboardAddr(cfg, dashboardAddrOverride(os.Getenv))
	// The name it listens on is one it can be opened under.
	hosts := append([]string{addr}, cfg.AllowedHosts...)
	servedDashboard.logger.Store(logger)
	if servedDashboard.stop != nil {
		if cfg.Enabled && servedDashboard.addr == addr && slices.Equal(servedDashboard.hosts, hosts) {
			return
		}
		servedDashboard.stop()
		servedDashboard.stop = nil
		miner.SetAnalyticsSink(nil)
		logger.Printf("Dashboard on http://%s stopped", servedDashboard.addr)
	}
	if !cfg.Enabled {
		return
	}
	store, err := dashboard.NewStore("analytics")
	if err != nil {
		logger.Errorf("dashboard disabled: %v", err)
		return
	}
	logf := func(format string, args ...interface{}) { servedDashboard.logger.Load().Errorf(format, args...) }
	store.LogTo(logf)
	server := dashboard.NewServer(store)
	server.AllowHosts(hosts)
	stop, err := server.Listen(addr, func(err error) {
		logf("dashboard stopped: %v", err)
	})
	if err != nil {
		logger.Errorf("dashboard disabled: %v", err)
		return
	}
	miner.SetAnalyticsSink(store)
	servedDashboard.addr, servedDashboard.hosts, servedDashboard.stop = addr, hosts, stop
	logger.Printf("Dashboard listening on http://%s", addr)
}
