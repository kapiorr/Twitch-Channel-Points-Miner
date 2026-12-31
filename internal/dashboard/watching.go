package dashboard

// RecordWatching notes which streamers are being watched from now on. The
// others no longer are. It is not kept in the history.
func (s *Store) RecordWatching(streamers []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, st := range s.streamers {
		st.watching = false
	}
	for _, streamer := range streamers {
		if st := s.streamers[cleanName(streamer)]; st != nil {
			// Only live streamers are watched, whatever the last snapshot said.
			st.watching, st.online = true, true
		}
	}
}
