package login

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Mmx233/BackoffCli/backoff"
	"github.com/Mmx233/BitSrunLoginGo/internal/config"
	log "github.com/sirupsen/logrus"
)

func quietLogger() *log.Logger {
	l := log.New()
	l.SetOutput(io.Discard)
	return l
}

func TestProbeTransitions(t *testing.T) {
	var reachable bool
	var logins, refreshes int
	m := monitor{
		logger: quietLogger(),
		policy: config.GuardianPolicy{Duration: 90, OfflineDuration: 5, Down: 2, Up: 2},
		probe: func(context.Context) error {
			if reachable {
				return nil
			}
			return errors.New("offline")
		},
		login:       func(context.Context) error { logins++; return nil },
		refreshDDNS: func() { refreshes++ },
	}
	for i, tc := range []struct {
		ok                bool
		seconds           time.Duration
		state             linkState
		logins, refreshes int
	}{
		{true, 5, unknown, 0, 0},
		{true, 90, online, 0, 1},
		{false, 5, online, 0, 1}, // 抖动，不触发认证
		{true, 90, online, 0, 2},
		{false, 5, online, 0, 2},
		{false, 5, offline, 1, 2}, // 登录成功也不能把失败的探测改判为在线
		{false, 5, offline, 2, 2},
		{true, 5, offline, 2, 2},
		{false, 5, offline, 3, 2},
		{true, 5, offline, 3, 2},
		{true, 90, online, 3, 3},
	} {
		reachable = tc.ok
		got := m.check(t.Context())
		if got != tc.seconds*time.Second || m.state != tc.state || logins != tc.logins || refreshes != tc.refreshes {
			t.Fatalf("step %d: wait %s, state %d, logins %d, refreshes %d; expected %+v", i, got, m.state, logins, refreshes, tc)
		}
	}
}

func TestPortalOnlyAndBackoff(t *testing.T) {
	failure := errors.New("unavailable")
	m := monitor{
		logger: quietLogger(),
		policy: config.GuardianPolicy{Duration: 90, OfflineDuration: 6},
		login:  func(context.Context) error { return failure },
	}
	if got := m.check(t.Context()); got != 6*time.Second || m.state != offline {
		t.Fatal("portal failure should switch to offline interval")
	}
	m.backoff = &backoff.Backoff{Config: backoff.Conf{
		InitialDuration: 2 * time.Second, MaxDuration: 5 * time.Second, ExponentFactor: 1, MaxRetry: 3,
	}}
	for _, seconds := range []time.Duration{2, 4, 5, 6, 2} {
		if got := m.check(t.Context()); got != seconds*time.Second {
			t.Fatalf("retry wait %s, expected %d seconds", got, seconds)
		}
	}
	failure = nil
	if got := m.check(t.Context()); got != 90*time.Second || m.state != online || m.retries != 0 {
		t.Fatal("portal success should return to online interval and reset retries")
	}
}

func TestBackoffDoesNotPauseProbes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		failure := errors.New("down")
		var probes, logins int
		m := monitor{
			logger:  quietLogger(),
			policy:  config.GuardianPolicy{Duration: 90, OfflineDuration: 5, Down: 1, Up: 1},
			probe:   func(context.Context) error { probes++; return failure },
			login:   func(context.Context) error { logins++; return failure },
			backoff: &backoff.Backoff{Config: backoff.Conf{InitialDuration: 12 * time.Second, MaxDuration: time.Minute, ExponentFactor: 1}},
		}
		for i, wantLogins := range []int{1, 1, 1, 2} {
			wait := m.check(t.Context())
			if wait != 5*time.Second || probes != i+1 || logins != wantLogins {
				t.Fatalf("step %d: wait %s, probes %d, logins %d", i, wait, probes, logins)
			}
			time.Sleep(wait)
		}
		failure = nil
		if got := m.check(t.Context()); got != 90*time.Second || m.retries != 0 || logins != 2 {
			t.Fatal("connectivity recovery must cancel pending login backoff")
		}
	})
}
