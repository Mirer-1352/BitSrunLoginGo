package login

import (
	"context"
	"time"

	"github.com/Mmx233/BackoffCli/backoff"
	"github.com/Mmx233/BitSrunLoginGo/internal/config"
	log "github.com/sirupsen/logrus"
)

type linkState uint8

const (
	unknown linkState = iota
	online
	offline
)

// 一个 monitor 只由该线路的 goroutine 使用。探测和登录共用线路，不共用成功判据。
type monitor struct {
	logger      log.FieldLogger
	policy      config.GuardianPolicy
	probe       probeFunc
	login       func(context.Context) error
	refreshDDNS func()

	state               linkState
	failures, successes uint
	backoff             *backoff.Backoff
	retries             uint
	retryDelay          time.Duration
	retryAt             time.Time
}

func (m *monitor) transition(state linkState) {
	if state == m.state {
		return
	}
	m.state = state
	if state == online {
		m.logger.Infof("线路在线，检查间隔 %s", m.policy.OnlineInterval())
	} else {
		m.logger.Warnf("线路离线，检查间隔 %s", m.policy.OfflineInterval())
	}
}

func (m *monitor) resetRetry() {
	m.retries = 0
	m.retryDelay = 0
	m.retryAt = time.Time{}
}

// 使用原退避算法计算下一次允许登录的时间，等待期间仍按离线周期探测外网。
func (m *monitor) failedLogin() time.Duration {
	if m.backoff == nil {
		return m.policy.OfflineInterval()
	}
	cfg := m.backoff.Config
	if cfg.MaxRetry != 0 && m.retries >= cfg.MaxRetry {
		m.resetRetry()
		return m.policy.OfflineInterval()
	}
	if m.retries == 0 {
		m.retryDelay = cfg.InitialDuration
	} else {
		m.retryDelay = m.backoff.NextWait(m.retryDelay)
	}
	m.retries++
	if m.retryDelay <= 0 {
		m.retryDelay = m.policy.OfflineInterval()
	}
	m.retryAt = time.Now().Add(m.retryDelay)
	m.logger.Debugf("登录退避 %s", m.retryDelay)
	return m.retryDelay
}

// check 只做一轮，返回从本轮结束到下次检查的等待时间。
func (m *monitor) check(ctx context.Context) time.Duration {
	if m.probe != nil {
		err := m.probe(ctx)
		if ctx.Err() != nil {
			return 0
		}
		if err == nil {
			m.failures = 0
			if m.state != online {
				m.successes++
				if m.successes < m.policy.Up {
					m.logger.Debugf("连续探测成功 %d/%d", m.successes, m.policy.Up)
					return m.policy.OfflineInterval()
				}
				m.transition(online)
			}
			m.resetRetry()
			if m.refreshDDNS != nil {
				m.refreshDDNS()
			}
			return m.policy.OnlineInterval()
		}

		m.successes = 0
		if m.state != offline {
			m.failures++
			m.logger.Warnf("连续探测失败 %d/%d: %v", m.failures, m.policy.Down, err)
			if m.failures < m.policy.Down {
				return m.policy.OfflineInterval()
			}
			m.transition(offline)
		} else {
			m.logger.Debugln("探测仍未恢复:", err)
		}
		if time.Now().Before(m.retryAt) {
			return m.policy.OfflineInterval()
		}
	}

	err := m.login(ctx)
	if ctx.Err() != nil {
		return 0
	}
	if err != nil {
		m.logger.Errorln("检查登录状态或登录失败:", err)
		m.transition(offline)
		wait := m.failedLogin()
		if m.probe == nil {
			return wait
		}
	} else {
		m.resetRetry()
		if m.probe == nil {
			m.transition(online)
			return m.policy.OnlineInterval()
		}
		// 认证成功不保证外网已经可达，下一轮探测通过后再切回在线间隔。
		m.logger.Debugln("深澜认证正常，等待下一轮外网探测")
	}
	return m.policy.OfflineInterval()
}
