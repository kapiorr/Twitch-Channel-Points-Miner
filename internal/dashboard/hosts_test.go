package dashboard

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestServer_hosts(t *testing.T) {
	store, _, _ := setup(t)
	server := NewServer(store)
	server.AllowHosts([]string{" Miner.Example.com ", "proxy.example.com:8443", "https://web.example.com/miner", ""})
	handler := server.Handler()

	for _, tc := range []struct {
		host string
		want int
	}{
		{"127.0.0.1:5000", http.StatusOK},
		{"192.168.1.20:5000", http.StatusOK},
		{"[::1]:5000", http.StatusOK},
		{"[fe80::1]", http.StatusOK},
		{"localhost:5000", http.StatusOK},
		{"LOCALHOST", http.StatusOK},
		{"nas:5000", http.StatusOK},
		{"nas.local:5000", http.StatusOK},
		{"nas.lan", http.StatusOK},
		{"miner.home.arpa", http.StatusOK},
		{"miner.example.com:5000", http.StatusOK},
		{"miner.example.com.", http.StatusOK},
		{"proxy.example.com", http.StatusOK},
		{"web.example.com", http.StatusOK},
		{"attacker.example", http.StatusForbidden},
		{"attacker.example:5000", http.StatusForbidden},
		{"localhost.attacker.example", http.StatusForbidden},
		{"127.0.0.1.attacker.example", http.StatusForbidden},
		{"miner.example.com.attacker.example", http.StatusForbidden},
	} {
		t.Run(tc.host, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/streamers", nil)
			req.Host = tc.host
			answer := httptest.NewRecorder()

			handler.ServeHTTP(answer, req)

			if answer.Code != tc.want {
				t.Errorf("status = %d, want %d", answer.Code, tc.want)
			}
		})
	}

	t.Run("a refusal names the setting", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = "miner.example.org"
		answer := httptest.NewRecorder()

		handler.ServeHTTP(answer, req)

		if got, want := answer.Body.String(), "The dashboard does not answer under the name \"miner.example.org\". Add it to dashboard.allowed_hosts in config.json.\n"; got != want {
			t.Errorf("body = %q, want %q", got, want)
		}
	})
}
