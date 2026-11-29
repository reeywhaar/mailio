// Package status keeps how a background job last went, for the admin interface: when it last
// tried, and what went wrong if anything did. In memory, so a restart starts it over, and the job
// tries again at once.
package status

import (
	"sync"
	"time"
)

// Last is one job's last try. The zero value is a job that has not tried yet.
type Last struct {
	mu  sync.Mutex
	try Try
}

// Try is when a job tried, and its error, "" for one that worked. At is zero before the first.
type Try struct {
	At    time.Time
	Error string
}

// Done records a try: err nil for one that worked.
func (l *Last) Done(at time.Time, err error) {
	t := Try{At: at}
	if err != nil {
		t.Error = err.Error()
	}
	l.mu.Lock()
	l.try = t
	l.mu.Unlock()
}

// Get is the last try.
func (l *Last) Get() Try {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.try
}
