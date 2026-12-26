package login

import (
	"context"
	"regexp"
	"sync"
	"time"

	"github.com/Mmx233/BackoffCli/backoff"
	"github.com/Mmx233/BitSrunLoginGo/internal/config"
	"github.com/Mmx233/BitSrunLoginGo/internal/config/flags"
	"github.com/Mmx233/BitSrunLoginGo/tools"
	log "github.com/sirupsen/logrus"
)

func Guardian(ctx context.Context, logger log.FieldLogger) {
	pattern := config.Settings.Basic.Interfaces
	gate := &startGate{}
	if pattern == "" {
		if flags.Interface == "" {
			guardLine(ctx, logger, nil, gate)
			return
		}
		// 指定线路暂时消失时不能通过默认路由探测或登录。
		pattern = "^" + regexp.QuoteMeta(flags.Interface) + "$"
	} else {
		gate.interval = time.Duration(config.Settings.Basic.InterfacesInterval) * time.Second
	}
	match, err := regexp.Compile(pattern)
	if err != nil {
		logger.Fatalln("interfaces 设置异常:", err)
	}
	watchInterfaces(ctx, logger, config.Settings.Guardian.ScanInterval(), func() ([]tools.Eth, error) {
		return tools.ActiveInterfaces(logger, match)
	}, func(ctx context.Context, eth *tools.Eth) {
		guardLine(ctx, logger.WithField("interface", eth.Name), eth, gate)
	})
}

func guardLine(ctx context.Context, logger log.FieldLogger, eth *tools.Eth, gate *startGate) {
	var name string
	if eth != nil {
		name = eth.Name
		logger.Infof("开始守护，源地址 %s", eth.IP())
	}
	p := config.Settings.Guardian.PolicyFor(name)
	s := newSession(ctx, SingleConf{
		Conf: Conf{Logger: logger, IsOnlineDetectLogDebugLevel: true},
		Eth:  eth, Meta: config.Meta, Form: formForInterface(logger, eth),
	})
	defer s.client.CloseIdleConnections()
	m := monitor{logger: logger, policy: p, probe: newProbe(eth, p), login: s.login}
	if config.Settings.DDNS.Enable {
		m.refreshDDNS = s.refreshDDNS
	}
	if config.Settings.Backoff.Enable {
		m.backoff = &backoff.Backoff{Config: config.BackoffConfig}
	}
	m.run(ctx, name, gate)
}

func (m *monitor) run(ctx context.Context, name string, gate *startGate) {
	for gate.wait(ctx, name) {
		delay := m.check(ctx)
		if ctx.Err() != nil {
			return
		}
		m.logger.Debugf("下次检查间隔 %s", delay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

// 仅错开不同网卡开始检查的时间，不在执行网络请求或登录退避时持锁。
type startGate struct {
	mu       sync.Mutex
	interval time.Duration
	last     string
	next     time.Time
}

func (g *startGate) wait(ctx context.Context, name string) bool {
	if g.interval <= 0 {
		return ctx.Err() == nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if d := time.Until(g.next); g.last != name && d > 0 {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d):
		}
	}
	if ctx.Err() != nil {
		return false
	}
	g.last, g.next = name, time.Now().Add(g.interval)
	return true
}

// 发现网卡仅访问本机。相同网卡和地址保留原有定时器、连续计数和退避状态。
func watchInterfaces(ctx context.Context, logger log.FieldLogger, interval time.Duration,
	scan func() ([]tools.Eth, error), run func(context.Context, *tools.Eth)) {
	type worker struct {
		addr   string
		cancel context.CancelFunc
		done   chan struct{}
	}
	workers := make(map[string]*worker)
	var waiting bool
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		interfaces, err := scan()
		if err != nil {
			logger.Warnln("扫描网卡失败:", err)
		} else {
			if len(interfaces) == 0 && !waiting {
				logger.Warnf("暂无可用匹配网卡，每 %s 重新扫描", interval)
			}
			waiting = len(interfaces) == 0
			seen := make(map[string]bool, len(interfaces))
			for _, eth := range interfaces {
				seen[eth.Name] = true
				old := workers[eth.Name]
				if old != nil && old.addr == eth.Addr.String() {
					continue
				}
				if old != nil {
					old.cancel()
				}
				child, cancel := context.WithCancel(ctx)
				w := &worker{eth.Addr.String(), cancel, make(chan struct{})}
				workers[eth.Name] = w
				wg.Go(func() {
					defer close(w.done)
					if old != nil {
						<-old.done
					}
					if child.Err() == nil {
						run(child, &eth)
					}
				})
			}
			for name, w := range workers {
				if !seen[name] {
					if w.addr != "" {
						logger.Warnf("网卡 %s 不可用，暂停该线路", name)
						w.cancel()
						w.addr = ""
					}
					select {
					case <-w.done:
						delete(workers, name)
					default:
					}
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}
