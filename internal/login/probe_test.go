package login

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mmx233/BitSrunLoginGo/internal/config"
	"github.com/Mmx233/BitSrunLoginGo/pkg/srun"
)

func testConfig(t *testing.T) {
	t.Helper()
	prev, timeout := config.Settings, config.Timeout
	config.Settings = &config.SettingsConf{
		Guardian:     config.GuardianConf{Enable: true},
		CustomHeader: map[string]any{"X-Portal-Header": "portal-only"},
	}
	config.Timeout = 2 * time.Second
	t.Cleanup(func() { config.Settings, config.Timeout = prev, timeout })
}

func TestHTTPProbe(t *testing.T) {
	testConfig(t)
	var redirected atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("X-Portal-Header") != "" || r.Header.Get("Cache-Control") != "no-cache" {
			t.Error("unexpected probe headers or method")
		}
		switch r.URL.Path {
		case "/online":
			w.WriteHeader(204)
		case "/login":
			fmt.Fprint(w, "<html>login</html>")
		case "/redirect":
			http.Redirect(w, r, "/should-not-follow", 302)
		default:
			redirected.Add(1)
			w.WriteHeader(204)
		}
	}))
	defer server.Close()
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	for _, tc := range []struct {
		path   string
		status uint
		ok     bool
	}{
		{"/online", 204, true},
		{"/redirect", 204, false},
		{"/login", 204, false},
		{"/login", 200, true},
	} {
		probe := newProbe(nil, config.GuardianPolicy{ProbeAddress: server.URL + tc.path, ProbeStatus: tc.status})
		if err := probe(t.Context()); (err == nil) != tc.ok {
			t.Errorf("%v: %v", tc, err)
		}
	}
	if redirected.Load() != 0 {
		t.Fatal("probe followed captive portal redirect")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := newProbe(nil, config.GuardianPolicy{ProbeAddress: server.URL + "/online?secret=hidden", ProbeStatus: 204})(ctx)
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("probe did not honor cancellation or redaction: %v", err)
	}
}

func TestProbeAndPortal(t *testing.T) {
	testConfig(t)
	var reachable, authenticated atomic.Bool
	var status, challenges, submits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/probe" {
			if !reachable.Load() {
				http.Redirect(w, r, "/login", 302)
			} else {
				w.WriteHeader(204)
			}
			return
		}
		if r.Header.Get("X-Portal-Header") != "portal-only" {
			t.Errorf("missing portal header for %s", r.URL.Path)
		}
		var data string
		switch r.URL.Path {
		case "/cgi-bin/rad_user_info":
			status.Add(1)
			data = `{"error":"not_online_error","client_ip":"192.0.2.1"}`
			if authenticated.Load() {
				data = `{"error":"ok","client_ip":"192.0.2.1"}`
			}
		case "/cgi-bin/get_challenge":
			challenges.Add(1)
			data = `{"challenge":"test-challenge-for-local-mock-only"}`
		case "/cgi-bin/srun_portal":
			submits.Add(1)
			if r.URL.Query().Get("username") != "local-test" {
				t.Error("unexpected login name")
			}
			authenticated.Store(true)
			data = `{"error":"ok"}`
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, "%s(%s)", r.URL.Query().Get("callback"), data)
	}))
	defer server.Close()
	logger := quietLogger()
	s := newSession(t.Context(), SingleConf{
		Conf: Conf{Logger: logger},
		Form: &srun.LoginForm{Domain: strings.TrimPrefix(server.URL, "http://"), Username: "local-test"},
		Meta: &srun.LoginMeta{Acid: "1", Enc: "srun_bx1", N: "200", Type: "1"},
	})
	defer s.client.CloseIdleConnections()
	p := config.GuardianPolicy{Duration: 60, OfflineDuration: 4, ProbeAddress: server.URL + "/probe", ProbeStatus: 204, Down: 1, Up: 1}
	m := monitor{logger: logger, policy: p, probe: newProbe(nil, p), login: s.login}
	for i, tc := range []struct {
		ok             bool
		seconds        time.Duration
		status, logins int32
	}{
		{true, 60, 0, 0}, // 在线不访问门户
		{false, 4, 1, 1}, // 确认掉线后发起认证
		{false, 4, 2, 1}, // 已认证但外网不通，不重复提交
		{true, 60, 2, 1},
	} {
		reachable.Store(tc.ok)
		got := m.check(t.Context())
		if got != tc.seconds*time.Second || status.Load() != tc.status || challenges.Load() != tc.logins || submits.Load() != tc.logins {
			t.Fatalf("step %d: wait %s status %d challenge %d submit %d", i, got, status.Load(), challenges.Load(), submits.Load())
		}
	}
}

func TestPingBindsInterface(t *testing.T) {
	testConfig(t)
	eth := testEth("eth0.2", "192.0.2.1")
	got := pingArgs(&eth, "192.0.2.3")
	want := []string{"-n", "-c", "1", "-S", "192.0.2.1", "192.0.2.3"}
	switch runtime.GOOS {
	case "windows":
		want = []string{"-4", "-n", "1", "-w", "2000", "-S", "192.0.2.1", "192.0.2.3"}
	case "linux", "android":
		want = []string{"-n", "-c", "1", "-I", "eth0.2", "192.0.2.3"}
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}
