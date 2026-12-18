package audit

import (
	"errors"
	"testing"
)

func TestIsRetryableWrite(t *testing.T) {
	cases := map[string]bool{
		"SQLITE_BUSY: database is locked": true,
		"error code = 2: database is locked": true,
		"database table is locked":          true,
		"some other error":                  false,
		"":                                  false,
	}
	for msg, want := range cases {
		if got := isRetryableWrite(errors.New(msg)); got != want {
			t.Errorf("isRetryableWrite(%q) = %v, want %v", msg, got, want)
		}
	}
}

func TestRetryWriteNonRetryableStopsImmediately(t *testing.T) {
	calls := 0
	err := retryWrite(func() error { calls++; return errors.New("boom") })
	if err == nil || calls != 1 {
		t.Fatalf("calls=%d err=%v, want 1 call and error", calls, err)
	}
}

func TestRetryWriteRetriesBusyThenSucceeds(t *testing.T) {
	calls := 0
	err := retryWrite(func() error {
		calls++
		if calls < 3 {
			return errors.New("SQLITE_BUSY: database is locked")
		}
		return nil
	})
	if err != nil || calls != 3 {
		t.Fatalf("calls=%d err=%v, want 3 calls and nil", calls, err)
	}
}
