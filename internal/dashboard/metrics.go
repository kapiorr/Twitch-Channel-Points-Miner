package dashboard

import (
	"fmt"
	"net/http"
	"strings"
)

// metric is one figure in the Prometheus text format, which OpenTelemetry
// collectors read as well.
type metric struct {
	name, kind, help string
	samples          []sample
}

// sample is one value of a metric. labels holds names and values in turn.
type sample struct {
	labels []string
	value  int
}

func (s *Server) handleMetrics(w http.ResponseWriter, _ *http.Request) {
	bets, err := s.store.Bets(0)
	if err != nil {
		http.Error(w, "failed to read bets", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	metrics := append(channelMetrics(s.store.Streamers()), betMetrics(strategyTotals(bets))...)
	_, _ = w.Write([]byte(metricsText(metrics)))
}

func channelMetrics(streamers []StreamerInfo) []metric {
	perChannel := func(name, help string, value func(StreamerInfo) int) metric {
		m := metric{name: name, kind: "gauge", help: help}
		for _, info := range streamers {
			m.samples = append(m.samples, sample{[]string{"channel", info.Name}, value(info)})
		}
		return m
	}
	return []metric{
		perChannel("twitch_miner_channel_points", "Channel points balance.",
			func(info StreamerInfo) int { return info.Points }),
		perChannel("twitch_miner_channel_session_points", "Change of the balance since the miner started.",
			func(info StreamerInfo) int { return info.SessionGain }),
		perChannel("twitch_miner_channel_online", "Whether the channel is live (1) or not (0).",
			func(info StreamerInfo) int { return oneIf(info.Online) }),
		perChannel("twitch_miner_channel_watching", "Whether the miner is watching the channel (1) or not (0).",
			func(info StreamerInfo) int { return oneIf(info.Watching) }),
	}
}

func betMetrics(strategies []StrategyTotals) []metric {
	settled := metric{name: "twitch_miner_bets_total", kind: "counter", help: "Settled bets by strategy and result."}
	staked := metric{name: "twitch_miner_bets_staked_points_total", kind: "counter", help: "Points staked on settled bets."}
	net := metric{name: "twitch_miner_bets_net_points", kind: "gauge", help: "Points won minus points lost on settled bets."}
	for _, totals := range strategies {
		strategy := []string{"strategy", totals.Strategy}
		settled.samples = append(settled.samples,
			sample{[]string{"strategy", totals.Strategy, "result", "win"}, totals.Won},
			sample{[]string{"strategy", totals.Strategy, "result", "lose"}, totals.Lost},
			sample{[]string{"strategy", totals.Strategy, "result", "refund"}, totals.Refunded},
		)
		staked.samples = append(staked.samples, sample{strategy, totals.Staked})
		net.samples = append(net.samples, sample{strategy, totals.Net})
	}
	return []metric{settled, staked, net}
}

func oneIf(yes bool) int {
	if yes {
		return 1
	}
	return 0
}

// metricsText words the metrics that have any samples.
func metricsText(metrics []metric) string {
	var text strings.Builder
	for _, m := range metrics {
		if len(m.samples) == 0 {
			continue
		}
		fmt.Fprintf(&text, "# HELP %s %s\n# TYPE %s %s\n", m.name, m.help, m.name, m.kind)
		for _, s := range m.samples {
			var labels []string
			for i := 0; i+1 < len(s.labels); i += 2 {
				labels = append(labels, s.labels[i]+"="+labelValue(s.labels[i+1]))
			}
			fmt.Fprintf(&text, "%s{%s} %d\n", m.name, strings.Join(labels, ","), s.value)
		}
	}
	return text.String()
}

var labelEscapes = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

// labelValue quotes a label's value the way the format asks for.
func labelValue(value string) string {
	return `"` + labelEscapes.Replace(value) + `"`
}
