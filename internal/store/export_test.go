package store

import "time"

// SetNow sets the clock, for tests that need time to pass.
func (s *Store) SetNow(now func() time.Time) { s.now = now }
