package status

import (
	"errors"
	"testing"
	"time"
)

func TestTheLastTryIsKeptAndAWorkingOneClearsTheError(t *testing.T) {
	var l Last
	if got := l.Get(); !got.At.IsZero() || got.Error != "" {
		t.Errorf("before any: %+v", got)
	}
	at := time.Unix(1_800_000_000, 0)
	l.Done(at, errors.New("connection refused"))
	if got := l.Get(); !got.At.Equal(at) || got.Error != "connection refused" {
		t.Errorf("failed: %+v", got)
	}
	l.Done(at.Add(time.Minute), nil)
	if got := l.Get(); !got.At.Equal(at.Add(time.Minute)) || got.Error != "" {
		t.Errorf("worked: %+v", got)
	}
}
