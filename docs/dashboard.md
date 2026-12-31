# Dashboard

A web page that opens on all your channels together: the total balance, a chart of it over time, and each channel's balance with how far it moved in the range, the one that gained most first. Pick a channel to see its own balance, its chart with the events behind it, and its activity log. The page refreshes itself every 45 seconds and works on a phone.

A green dot is a channel that is live, and a ring around it one the miner is watching right now.

Every view has its own address, such as `http://localhost:5000/#some_channel`, so it can be bookmarked.

| Key | Does |
|---|---|
| `/` | Filter the channels. |
| `J`, `K` | Next and previous channel. |
| `A` | All channels. |
| `1`, `2`, `3`, `4` | The last 24 hours, 7 days, 30 days, all time. |
| `T` | Light or dark. |
| `?` | Show these keys on the page. |

```json
"dashboard": {
  "enabled": true,
  "host": "127.0.0.1",
  "port": 5000,
  "allowed_hosts": []
}
```

It is on by default at <http://localhost:5000>. Set `enabled` to `false` to turn it off; history is then no longer recorded either. A change to these settings is [picked up while the miner runs](configuration.md#changing-settings-while-the-miner-runs): the page moves to the new address, or stops.

## Reaching it from another machine

With the default `host` of `127.0.0.1` the page only answers on the machine the miner runs on. Set `host` to `0.0.0.0` to answer on every network interface.

The environment variable `TCPM_DASHBOARD_ADDR` (for example `0.0.0.0:8080`) overrides both `host` and `port`. Its older name, `TCPM_ANALYTICS_ADDR`, still works; when both are set, `TCPM_DASHBOARD_ADDR` is used. The Docker image sets the address to `0.0.0.0:5000` so the page is reachable through the published port, whatever the config says.

The page opens under an IP address, a name without a dot such as `localhost` or `nas`, and names ending in `.local`, `.lan`, `.internal`, `.home.arpa` or `.localhost`. Under any other name, for example the domain of a reverse proxy, it is refused until you add that name:

```json
"allowed_hosts": ["miner.example.com"]
```

This stops websites from reading the dashboard through your browser.

**The dashboard has no login.** Anyone who can reach the port can read your balances and activity. Keep it on your own network or behind a reverse proxy that adds authentication, and never open the port to the internet. In `compose.yaml`, publishing the port as `"127.0.0.1:5000:5000"` keeps it on the Docker host.

## History

History is stored in the `analytics/` folder as plain JSONL files, per streamer. A balance snapshot is added every 5 minutes, and each gain, bet and claim as it happens.

Every bet is also kept in `analytics/bets.jsonl` once its result is known: the strategy, the stake, how the voters and the pool stood, and what it won or lost. With all channels shown, **Bets by strategy** adds them up, so you can see whether a strategy is actually earning points, and **Latest bets** lists the newest ones: what was bet on, the stake and how it came out. A channel's name there opens that channel, and a channel's own page lists the latest bets placed on it.

- To reset one streamer, delete their files in `analytics/`.
- To start over, delete the folder.
- To keep history across reinstalls, keep the folder (in Docker it is inside `./data`).

The dashboard shows real streamer names even with `anonymize_logs` on; that option only affects the console and the log file.

## JSON API

The page reads four endpoints, which you can use yourself. The **JSON** link at the top of the page opens the one behind the view you are looking at.

| Request | Returns |
|---|---|
| `GET /api/streamers` | Every streamer with their current balance, whether they are live (`online`) and whether the miner is watching them right now (`watching`). |
| `GET /api/overview?range=24h` | The total balance of all streamers as a series, and each streamer's balance with its change in the range, the largest gain first. `range` as below. |
| `GET /api/bets` | How each bet strategy has done over every settled bet, and the 50 newest bets with the figures they were decided from. |
| `GET /api/streamer/{name}?range=24h` | One streamer's balance series and events. `range` is `24h` (default), `7d`, `30d` or `all`. |

## Metrics

`GET /metrics` returns the same figures for monitoring tools, in the Prometheus text format. Prometheus reads it directly, and an OpenTelemetry Collector through its `prometheus` receiver:

```yaml
receivers:
  prometheus:
    config:
      scrape_configs:
        - job_name: twitch-miner
          scrape_interval: 60s
          static_configs:
            - targets: ["localhost:5000"]
```

| Metric | Labels | Is |
|---|---|---|
| `twitch_miner_channel_points` | `channel` | The balance. |
| `twitch_miner_channel_session_points` | `channel` | How far the balance moved since the miner started. |
| `twitch_miner_channel_online` | `channel` | 1 while the channel is live. |
| `twitch_miner_channel_watching` | `channel` | 1 while the miner is watching the channel. |
| `twitch_miner_bets_total` | `strategy`, `result` | Settled bets; `result` is `win`, `lose` or `refund`. |
| `twitch_miner_bets_staked_points_total` | `strategy` | Points staked on settled bets. |
| `twitch_miner_bets_net_points` | `strategy` | Points won minus points lost on bets. |

A tool that reaches the miner under a domain name needs that name in `allowed_hosts`, as above.
