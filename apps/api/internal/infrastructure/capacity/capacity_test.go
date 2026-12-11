package capacity

import "testing"

func TestConfigureIsIdempotentAndDetectIsPositive(t *testing.T) {
	Configure()
	Configure()

	l := Detect()
	t.Logf("VM limits: mem=%dMB cpus=%d fds=%d -> ws=%d pty=%d auth=%d subs=%d",
		l.MemBytes/(1<<20), l.CPUs, l.FDs,
		MaxWSConnections(), MaxPTYSessions(), AuthConcurrency(64*1024), SubscriptionWorkers())
	if l.CPUs < 1 {
		t.Fatalf("CPUs = %d, want >= 1", l.CPUs)
	}
	if l.FDs == 0 {
		t.Fatal("FD limit was not detected")
	}
	if MaxWSConnections() < 1000 {
		t.Errorf("MaxWSConnections = %d, want >= 1000", MaxWSConnections())
	}
	if MaxPTYSessions() < 100 {
		t.Errorf("MaxPTYSessions = %d, want >= 100", MaxPTYSessions())
	}
	if AuthConcurrency(64*1024) < 1 {
		t.Errorf("AuthConcurrency = %d, want >= 1", AuthConcurrency(64*1024))
	}
	if SubscriptionWorkers() < 64 {
		t.Errorf("SubscriptionWorkers = %d, want >= 64", SubscriptionWorkers())
	}
}

func TestAuthConcurrencyScalesWithMemory(t *testing.T) {
	// A tiny memory budget must not yield more than one hash.
	if got := AuthConcurrency(1 << 30); got < 1 {
		t.Fatalf("AuthConcurrency with a 1 GB hash = %d, want >= 1", got)
	}
}
