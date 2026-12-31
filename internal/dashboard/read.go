package dashboard

import "sort"

// Known reports whether name is a recorded streamer.
func (s *Store) Known(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.streamers[name]
	return ok
}

// Streamers returns the live summary of every known streamer, sorted by name.
func (s *Store) Streamers() []StreamerInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]StreamerInfo, 0, len(s.streamers))
	for name, st := range s.streamers {
		info := StreamerInfo{Name: name, Points: st.last.P, Online: st.online, Watching: st.watching, Updated: st.last.T}
		if st.hasSession {
			info.SessionGain = st.last.P - st.sessionP
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
