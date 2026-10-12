package caches

import "sync"

type Snapshots struct {
	mu   sync.Mutex
	last map[string]string
}

func NewSnapshots() *Snapshots {
	return &Snapshots{last: make(map[string]string)}
}

func (s *Snapshots) Changed(key, hash string) bool {
	if hash == "" {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last[key] == hash {
		return false
	}
	s.last[key] = hash
	return true
}

func (s *Snapshots) Size() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.last)
}
