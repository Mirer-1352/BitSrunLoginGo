package config

import (
	"reflect"
	"testing"
	"time"
)

func TestLegacyGuardianConfig(t *testing.T) {
	for _, tc := range []struct {
		reader Reader
		data   string
	}{
		{Yaml{}, "guardian:\n  enable: true\n  duration: 3600\n"},
		{Json{}, `{"guardian":{"enable":true,"duration":3600}}`},
	} {
		var s SettingsConf
		if err := tc.reader.Unmarshal([]byte(tc.data), &s); err != nil {
			t.Fatal(err)
		}
		if err := s.validateGuardian(); err != nil {
			t.Fatal(err)
		}
		p := s.Guardian.PolicyFor("eth0")
		if !s.Guardian.Enable || p.OnlineInterval() != time.Hour || p.OfflineInterval() != time.Hour ||
			p.ProbeAddress != "" || p.Up != 1 || p.Down != 1 || s.Basic.Timeout != 5 {
			t.Fatalf("legacy config changed: %+v, timeout %d", p, s.Basic.Timeout)
		}
	}
}

func TestPerInterfacePolicy(t *testing.T) {
	data := `guardian:
  enable: true
  duration: 120
  offline_duration: 12
  probe_address: https://example.org/generate_204
  down: 2
  up: 3
  interfaces:
    eth0.2:
      duration: 300
      probe_address: 192.0.2.1
    eth0.3:
      offline_duration: 5
      probe_status: 200
      up: 1
`
	var s SettingsConf
	if err := (Yaml{}).Unmarshal([]byte(data), &s); err != nil {
		t.Fatal(err)
	}
	if err := s.validateGuardian(); err != nil {
		t.Fatal(err)
	}
	g := s.Guardian
	if got := g.ScanInterval(); got != 5*time.Second {
		t.Fatalf("scan interval %s", got)
	}
	for name, want := range map[string]GuardianPolicy{
		"eth0.2": {300, 12, "192.0.2.1", 204, 2, 3},
		"eth0.3": {120, 5, "https://example.org/generate_204", 200, 2, 1},
		"other":  {120, 12, "https://example.org/generate_204", 204, 2, 3},
	} {
		if got := g.PolicyFor(name); got != want {
			t.Errorf("%s policy = %+v, want %+v", name, got, want)
		}
	}
	for _, r := range []Reader{Yaml{}, Json{}} {
		data, err := r.Marshal(&s)
		if err != nil {
			t.Fatal(err)
		}
		var copy SettingsConf
		if err := r.Unmarshal(data, &copy); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(g, copy.Guardian) {
			t.Errorf("%T failed to round-trip: %+v", r, copy.Guardian)
		}
	}
	g.OfflineDuration = 0
	if got := g.PolicyFor("eth0.2").OfflineDuration; got != 300 {
		t.Errorf("expected to inherit local duration, got %d", got)
	}
}

func TestValidateGuardian(t *testing.T) {
	s := defaultConfig.Settings
	s.Guardian.Enable = true
	for _, addr := range []string{"", "192.0.2.1", "http://localhost:8080/a", "https://example.org/generate_204"} {
		s.Guardian.ProbeAddress = addr
		if err := s.validateGuardian(); err != nil {
			t.Errorf("rejected %q: %v", addr, err)
		}
	}
	for _, addr := range []string{"-I", "127.0.0.1 x", "0.0.0.0", "255.255.255.255", "224.0.0.1", "bad", "http://", "ftp://example.org", "http://user:pw@example.org", "https://host:99999"} {
		s.Guardian.ProbeAddress = addr
		if err := s.validateGuardian(); err == nil {
			t.Errorf("accepted invalid address %q", addr)
		}
	}
	s.Guardian.ProbeAddress = ""
	s.Guardian.Interfaces = map[string]GuardianPolicy{"eth0": {ProbeStatus: 302}}
	if s.validateGuardian() == nil {
		t.Error("accepted redirect status in override")
	}
	s.Guardian.Interfaces = nil
	s.Guardian.Duration = 0
	if s.validateGuardian() == nil {
		t.Error("zero interval would spin")
	}
	s.Guardian.Enable = false
	if err := s.validateGuardian(); err != nil {
		t.Error("one-shot mode must ignore guardian settings")
	}
}
