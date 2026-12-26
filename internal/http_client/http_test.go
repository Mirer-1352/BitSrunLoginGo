package http_client

import (
	"context"
	"net"
	"net/http"
	"runtime"
	"testing"
	"time"

	"github.com/Mmx233/BitSrunLoginGo/internal/config"
	"github.com/Mmx233/BitSrunLoginGo/tools"
)

func TestDNSBinding(t *testing.T) {
	eth := &tools.Eth{Name: "wan.2", Addr: &net.TCPAddr{IP: net.ParseIP("192.0.2.3")}}
	for _, network := range []string{"udp", "tcp", "udp4", "tcp4"} {
		d := dnsDialer(eth, network, "192.0.2.53:53")
		if d.LocalAddr == nil || d.LocalAddr.String() != "192.0.2.3:0" || d.LocalAddr.Network() != network[:3] {
			t.Fatalf("%s local source %v", network, d.LocalAddr)
		}
		if (runtime.GOOS == "linux" || runtime.GOOS == "android") && d.Control == nil {
			t.Fatal("Linux DNS socket is not device bound")
		}
		for _, server := range []string{"127.0.0.1:53", "[::1]:53", "localhost:5353"} {
			d = dnsDialer(eth, network, server)
			if d.LocalAddr != nil || d.Control != nil {
				t.Fatalf("local resolver %s must not bind to a WAN device", server)
			}
		}
	}
}

func TestProbeDoesNotInheritPortalOptions(t *testing.T) {
	prev, timeout := config.Settings, config.Timeout
	t.Cleanup(func() { config.Settings, config.Timeout = prev, timeout })
	config.Settings = &config.SettingsConf{
		Basic:    config.BasicConf{SkipCertVerify: true, DNSServer: "192.0.2.53"},
		Guardian: config.GuardianConf{Enable: true},
	}
	config.Timeout = 3 * time.Second
	eth := &tools.Eth{Name: "wan.2", Addr: &net.TCPAddr{IP: net.ParseIP("192.0.2.3")}}
	client := NewProbeClient(eth)
	tr := client.Transport.(*http.Transport)
	if tr.Proxy != nil || !tr.DisableKeepAlives || (tr.TLSClientConfig != nil && tr.TLSClientConfig.InsecureSkipVerify) ||
		client.Timeout != config.Timeout || client.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("probe must use direct, verified, fresh HTTP requests with a deadline")
	}
	portal := CreateClientFromEth(context.Background(), eth).Transport.(*http.Transport)
	if portal.Proxy != nil || !portal.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("bound portal must use its own TLS settings and no environment proxy")
	}
	if newDialer(eth).Resolver == nil {
		t.Fatal("explicit DNS was ignored")
	}
	if CreateClientFromEth(context.Background(), nil).Transport.(*http.Transport).Proxy == nil {
		t.Fatal("default portal client lost its proxy setting")
	}
}
