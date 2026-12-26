package login

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Mmx233/BitSrunLoginGo/internal/config"
	"github.com/Mmx233/BitSrunLoginGo/pkg/srun"
	"github.com/Mmx233/BitSrunLoginGo/tools"
)

func testEth(name, ip string) tools.Eth {
	return tools.Eth{Name: name, Addr: &net.TCPAddr{IP: net.ParseIP(ip)}}
}

func TestCancelInFlightPortal(t *testing.T) {
	testConfig(t)
	prevForm, prevMeta := config.Form, config.Meta
	t.Cleanup(func() { config.Form, config.Meta = prevForm, prevMeta })
	var calls atomic.Int32
	started := make(chan struct{})
	aborted := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) != 1 || r.URL.Path != "/cgi-bin/rad_user_info" {
			t.Errorf("unexpected request %q", r.URL.Path)
			return
		}
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
		close(aborted)
	}))
	defer server.Close()
	config.Timeout = 10 * time.Second
	config.Form = &srun.LoginForm{Domain: strings.TrimPrefix(server.URL, "http://")}
	config.Meta = &srun.LoginMeta{}
	config.Settings.Guardian.Duration = 300
	config.Settings.Backoff.Enable = true
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		Guardian(ctx, quietLogger())
	}()
	for _, ch := range []chan struct{}{started, aborted, done} {
		select {
		case <-ch:
			if ch == started {
				cancel()
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("cancellation stalled after %d request(s)", calls.Load())
		}
	}
}

func TestIndependentLineTimers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		start := time.Now()
		gate := &startGate{}
		var fast, slow []int
		var calls int
		release := make(chan struct{})
		a := monitor{
			logger: quietLogger(),
			policy: config.GuardianPolicy{Duration: 10, OfflineDuration: 2, Down: 1, Up: 1},
			probe: func(context.Context) error {
				fast = append(fast, int(time.Since(start)/time.Second))
				if len(fast) < 3 {
					return errors.New("down")
				}
				return nil
			},
			login: func(context.Context) error { calls++; return nil },
		}
		b := monitor{
			logger: quietLogger(),
			policy: config.GuardianPolicy{Duration: 7, OfflineDuration: 3},
			login: func(context.Context) error {
				slow = append(slow, int(time.Since(start)/time.Second))
				select {
				case <-ctx.Done():
				case <-release:
				}
				return nil
			},
		}
		go b.run(ctx, "wanB", gate)
		go a.run(ctx, "wanA", gate)
		time.Sleep(5 * time.Second)
		close(release)
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if !slices.Equal(fast, []int{0, 2, 4, 14}) || !slices.Equal(slow, []int{0, 12}) || calls != 2 {
			t.Fatalf("unexpected checks: A %v B %v login count %d", fast, slow, calls)
		}
	})
}

func TestWatchInterfaces(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		a := testEth("eth0", "192.0.2.1")
		b := testEth("eth1", "192.0.2.2")
		changed := testEth("eth0", "192.0.2.3")
		type snapshot struct {
			interfaces []tools.Eth
			err        error
		}
		scans := make(chan snapshot, 1)
		scans <- snapshot{}
		var mu sync.Mutex
		active := map[string]string{}
		starts := map[string]int{}
		go watchInterfaces(ctx, quietLogger(), time.Second, func() ([]tools.Eth, error) {
			result := <-scans
			return result.interfaces, result.err
		}, func(ctx context.Context, eth *tools.Eth) {
			mu.Lock()
			if _, exists := active[eth.Name]; exists {
				t.Error("two workers active on the same interface")
			}
			active[eth.Name] = eth.IP().String()
			starts[eth.Name]++
			mu.Unlock()
			<-ctx.Done()
			mu.Lock()
			delete(active, eth.Name)
			mu.Unlock()
		})
		synctest.Wait()
		tick := func(err error, interfaces ...tools.Eth) {
			t.Helper()
			scans <- snapshot{interfaces, err}
			time.Sleep(time.Second)
			synctest.Wait()
		}
		if len(starts) > 0 {
			t.Fatal("must not fall back to a default interface")
		}
		tick(nil, a, b)
		tick(nil, a, b)
		tick(errors.New("temporary enumeration error"))
		if len(active) != 2 || starts[a.Name] != 1 || starts[b.Name] != 1 {
			t.Fatalf("unexpected restarts: %v / %v", active, starts)
		}
		tick(nil, changed)
		if len(active) != 1 || active[a.Name] != "192.0.2.3" || starts[a.Name] != 2 {
			t.Fatalf("stale interface after change: %v / %v", active, starts)
		}
		tick(nil, changed, b)
		if starts[b.Name] != 2 || starts[a.Name] != 2 {
			t.Fatalf("did not restore only the lost interface: %v", starts)
		}
		cancel()
		synctest.Wait()
		if len(active) != 0 {
			t.Fatalf("workers survived cancellation: %v", active)
		}
	})
}

func TestInterfaceStartSpacing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := startGate{interval: 3 * time.Second}
		start := time.Now()
		for _, name := range []string{"eth0", "eth0", "eth1", "eth0"} {
			if !g.wait(t.Context(), name) {
				t.Fatal("unexpected cancellation")
			}
		}
		if d := time.Since(start); d != 6*time.Second {
			t.Fatalf("separation across switches: %v", d)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if g.wait(ctx, "eth1") || time.Since(start) != 6*time.Second {
			t.Fatal("canceled line must not reserve a start time")
		}
	})
}
