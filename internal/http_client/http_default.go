//go:build !linux

package http_client

import (
	"net"

	"github.com/Mmx233/BitSrunLoginGo/internal/config"
	"github.com/Mmx233/BitSrunLoginGo/tools"
)

func boundDialer(eth *tools.Eth) *net.Dialer {
	var addr net.Addr
	if eth != nil {
		addr = eth.Addr
	}

	return &net.Dialer{
		Timeout:   config.Timeout,
		LocalAddr: addr,
	}
}
