package dashboard

import (
	"errors"
	"io/fs"
	"net"
	"net/http"
	"time"
)

// Server serves the dashboard UI and its JSON API.
type Server struct {
	store *Store
	// files, when set, is where the page is read from on every request,
	// instead of the copy built into the program.
	files fs.FS
	// hosts are the names of AllowHosts.
	hosts map[string]struct{}
}

func NewServer(store *Store) *Server {
	return &Server{store: store, hosts: make(map[string]struct{})}
}

// ServeWebFrom makes the server put the page together from files on every
// request, so that an edit shows on the next reload. files is the folder that
// holds "web". It is for working on the page; the miner never calls it.
func (s *Server) ServeWebFrom(files fs.FS) {
	s.files = files
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /api/streamers", s.handleStreamers)
	mux.HandleFunc("GET /api/overview", s.handleOverview)
	mux.HandleFunc("GET /api/streamer/{name}", s.handleStreamer)
	mux.HandleFunc("GET /api/bets", s.handleBets)
	mux.HandleFunc("GET /metrics", s.handleMetrics)
	return s.onlyKnownHosts(mux)
}

// Listen serves the dashboard on addr in the background. It fails when the
// address cannot be listened on. stop closes the listener and every open
// connection, after which the address is free again. failed is called if
// serving ends for any other reason.
func (s *Server) Listen(addr string, failed func(error)) (stop func(), err error) {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	go func() {
		if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			failed(err)
		}
	}()
	return func() { _ = srv.Close() }, nil
}
