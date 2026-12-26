package config

import (
	"cmp"
	"fmt"
	"math"
	"net/netip"
	"net/url"
	"strconv"
	"time"
)

type GuardianConf struct {
	Enable         bool `json:"enable" yaml:"enable"`
	GuardianPolicy `yaml:",inline"`
	Interfaces     map[string]GuardianPolicy `json:"interfaces,omitempty" yaml:"interfaces,omitempty"`
}

// GuardianPolicy 的时间单位为秒。网卡配置的零值继承全局配置。
type GuardianPolicy struct {
	Duration        uint   `json:"duration" yaml:"duration"`
	OfflineDuration uint   `json:"offline_duration" yaml:"offline_duration"`
	ProbeAddress    string `json:"probe_address" yaml:"probe_address"`
	ProbeStatus     uint   `json:"probe_status" yaml:"probe_status"`
	Down            uint   `json:"down" yaml:"down"`
	Up              uint   `json:"up" yaml:"up"`
}

func (g GuardianConf) PolicyFor(name string) GuardianPolicy {
	p := g.Interfaces[name]
	p.Duration = cmp.Or(p.Duration, g.Duration)
	p.OfflineDuration = cmp.Or(p.OfflineDuration, g.OfflineDuration, p.Duration)
	p.ProbeAddress = cmp.Or(p.ProbeAddress, g.ProbeAddress)
	p.ProbeStatus = cmp.Or(p.ProbeStatus, g.ProbeStatus, 204)
	p.Down = cmp.Or(p.Down, g.Down, 1)
	p.Up = cmp.Or(p.Up, g.Up, 1)
	return p
}

func (p GuardianPolicy) OnlineInterval() time.Duration {
	return time.Duration(p.Duration) * time.Second
}

func (p GuardianPolicy) OfflineInterval() time.Duration {
	return time.Duration(p.OfflineDuration) * time.Second
}

// ScanInterval 控制网卡发现和 IP 变化检测，不产生网络请求。
func (g GuardianConf) ScanInterval() time.Duration {
	p := g.PolicyFor("")
	d := min(p.OnlineInterval(), p.OfflineInterval())
	for name := range g.Interfaces {
		p = g.PolicyFor(name)
		d = min(d, p.OnlineInterval(), p.OfflineInterval())
	}
	return d
}

const maxSeconds = uint64(math.MaxInt64 / int64(time.Second))

func (s *SettingsConf) validateGuardian() error {
	if !s.Guardian.Enable {
		return nil
	}
	if s.Basic.Timeout == 0 {
		s.Basic.Timeout = defaultConfig.Settings.Basic.Timeout
	}
	if uint64(s.Basic.Timeout) > maxSeconds || uint64(s.Basic.InterfacesInterval) > maxSeconds {
		return fmt.Errorf("basic.timeout 或 interfaces_interval 超出范围")
	}
	if err := s.Guardian.PolicyFor("").validate(); err != nil {
		return err
	}
	for name := range s.Guardian.Interfaces {
		if name == "" {
			return fmt.Errorf("guardian.interfaces 的网卡名不能为空")
		}
		if err := s.Guardian.PolicyFor(name).validate(); err != nil {
			return fmt.Errorf("网卡 %s: %w", name, err)
		}
	}
	return nil
}

func (p GuardianPolicy) validate() error {
	if p.Duration == 0 || uint64(p.Duration) > maxSeconds || uint64(p.OfflineDuration) > maxSeconds {
		return fmt.Errorf("duration 必须为正整数，offline_duration 必须为非负整数，且均不能超过 %d 秒", maxSeconds)
	}
	if p.ProbeStatus < 200 || p.ProbeStatus > 299 {
		return fmt.Errorf("probe_status 应为 200 到 299 之间的 HTTP 状态码")
	}
	if p.ProbeAddress == "" {
		return nil
	}
	if ip, err := netip.ParseAddr(p.ProbeAddress); err == nil && ip.Is4() && (ip.IsGlobalUnicast() || ip.IsLoopback() || ip.IsLinkLocalUnicast()) {
		return nil
	}
	u, err := url.Parse(p.ProbeAddress)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return fmt.Errorf("probe_address 应为 IPv4 地址或不含凭据和片段的 HTTP(S) URL")
	}
	if u.Port() != "" {
		if port, err := strconv.ParseUint(u.Port(), 10, 16); err != nil || port == 0 {
			return fmt.Errorf("probe_address 端口无效")
		}
	}
	return nil
}
