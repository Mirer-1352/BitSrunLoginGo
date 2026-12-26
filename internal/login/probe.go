package login

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"os/exec"

	"github.com/Mmx233/BitSrunLoginGo/internal/config"
	"github.com/Mmx233/BitSrunLoginGo/internal/http_client"
	"github.com/Mmx233/BitSrunLoginGo/tools"
)

type probeFunc func(context.Context) error

func newProbe(eth *tools.Eth, policy config.GuardianPolicy) probeFunc {
	if policy.ProbeAddress == "" {
		return nil
	}
	if ip, err := netip.ParseAddr(policy.ProbeAddress); err == nil {
		return func(ctx context.Context) error {
			ctx, cancel := context.WithTimeout(ctx, config.Timeout)
			defer cancel()
			cmd := exec.CommandContext(ctx, "ping", pingArgs(eth, ip.String())...)
			err := runPing(cmd)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
	}

	client := http_client.NewProbeClient(eth)
	return func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, policy.ProbeAddress, nil)
		if err != nil {
			return errors.New("无法创建探测请求")
		}
		req.Header.Set("Cache-Control", "no-cache")
		resp, err := client.Do(req)
		if err != nil {
			// 不将探测 URL 中可能包含的查询参数写入日志。
			var urlErr *url.Error
			if errors.As(err, &urlErr) {
				return urlErr.Err
			}
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != int(policy.ProbeStatus) {
			return fmt.Errorf("HTTP %d，期望 %d", resp.StatusCode, policy.ProbeStatus)
		}
		return nil
	}
}
