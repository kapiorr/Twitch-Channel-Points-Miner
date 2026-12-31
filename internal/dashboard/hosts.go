package dashboard

import (
	"fmt"
	"net"
	"net/http"
	"strings"
)

// localSuffixes end names that the internet's name servers never answer for.
var localSuffixes = []string{".localhost", ".local", ".lan", ".internal", ".home.arpa"}

// AllowHosts makes the server also answer under these host names, for example
// the one a reverse proxy is reached by.
func (s *Server) AllowHosts(names []string) {
	for _, name := range names {
		if name = hostName(name); name != "" {
			s.hosts[name] = struct{}{}
		}
	}
}

// onlyKnownHosts refuses requests for a host name that is not this server's.
// Otherwise any website could point a name of its own at this machine and read
// the dashboard through a visitor's browser (DNS rebinding).
func (s *Server) onlyKnownHosts(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if name := hostName(r.Host); !s.knowsHost(name) {
			http.Error(w, fmt.Sprintf("The dashboard does not answer under the name %q. Add it to dashboard.allowed_hosts in config.json.", name), http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// knowsHost accepts what a website cannot make its visitors' browsers send: an
// IP address, a name without a dot such as "localhost" or "nas", a name that
// only exists on a home network, and the names of AllowHosts.
func (s *Server) knowsHost(name string) bool {
	if _, ok := s.hosts[name]; ok || net.ParseIP(name) != nil || !strings.Contains(name, ".") {
		return true
	}
	for _, suffix := range localSuffixes {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

// hostName is a Host header, or a configured name or address, without its port, brackets
// and final dot, in lower case.
func hostName(raw string) string {
	name := strings.ToLower(strings.TrimSpace(raw))
	if _, address, ok := strings.Cut(name, "://"); ok {
		name, _, _ = strings.Cut(address, "/")
	}
	if host, _, err := net.SplitHostPort(name); err == nil {
		name = host
	}
	return strings.TrimSuffix(strings.Trim(name, "[]"), ".")
}
