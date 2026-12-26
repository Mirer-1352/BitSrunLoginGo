package http_client

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"strings"

	"github.com/Mmx233/BitSrunLoginGo/internal/config"
	"github.com/Mmx233/BitSrunLoginGo/tools"
)

func newDialer(eth *tools.Eth) *net.Dialer {
	d := boundDialer(eth)
	if server := config.Settings.Basic.DNSServer; server != "" {
		if !config.Settings.Guardian.Enable {
			eth = nil
		}
		d.Resolver = resolverFromServers([]string{ensureDNSPort(server)}, eth)
	} else {
		d.Resolver = platformResolver()
	}
	return d
}

// 外部 DNS 查询与 HTTP 走同一网卡。路由器本机的回环解析服务保留本地路由。
func dnsDialer(eth *tools.Eth, network, server string) *net.Dialer {
	host, _, _ := net.SplitHostPort(server)
	if strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback() {
		eth = nil
	}
	d := boundDialer(eth)
	if eth != nil && strings.HasPrefix(network, "udp") {
		d.LocalAddr = &net.UDPAddr{IP: eth.IP()}
	}
	return d
}

// resolverFromServers 构造将查询定向到指定 DNS 服务器的解析器，
// 按顺序尝试直到某个可用。调用方需保证 servers 非空。
func resolverFromServers(servers []string, eth *tools.Eth) *net.Resolver {
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var err error
			for _, server := range servers {
				dialer := dnsDialer(eth, network, server)
				var conn net.Conn
				if conn, err = dialer.DialContext(ctx, network, server); err == nil {
					return conn, nil
				}
			}
			return nil, err
		},
	}
}

// ensureDNSPort 为缺少端口的地址补全默认 DNS 端口 53。
func ensureDNSPort(addr string) string {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return net.JoinHostPort(addr, "53")
	}
	return addr
}

// 每条线路持有自己的连接池，地址变更时由守护进程关闭并重建。
func CreateClientFromEth(ctx context.Context, eth *tools.Eth) *http.Client {
	dialer := newDialer(eth)
	transport := &http.Transport{
		DialContext:         dialer.DialContext,
		TLSHandshakeTimeout: config.Timeout,
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: config.Settings.Basic.SkipCertVerify},
	}
	if eth == nil || !config.Settings.Guardian.Enable {
		transport.Proxy = http.ProxyFromEnvironment
	}
	client := &http.Client{Transport: transport, Timeout: config.Timeout}
	if ctx.Done() != nil {
		client.Transport = &lineTransport{transport, ctx}
	}
	return client
}

// 探测必须直连目标，不复用旧连接，不继承登录服务器的证书例外或请求头。
func NewProbeClient(eth *tools.Eth) *http.Client {
	dialer := newDialer(eth)
	return &http.Client{
		Timeout: config.Timeout,
		Transport: &http.Transport{
			DialContext:       dialer.DialContext,
			DisableKeepAlives: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
