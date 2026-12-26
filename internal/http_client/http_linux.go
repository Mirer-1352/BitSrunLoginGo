package http_client

import (
	"net"
	"syscall"

	"github.com/Mmx233/BitSrunLoginGo/internal/config"
	"github.com/Mmx233/BitSrunLoginGo/tools"
)

func boundDialer(eth *tools.Eth) *net.Dialer {
	dialer := net.Dialer{
		Timeout: config.Timeout,
	}
	if eth != nil {
		dialer.LocalAddr = eth.Addr
		ethName := eth.Name
		dialer.Control = func(network string, address string, c syscall.RawConn) error {
			var opErr error
			fn := func(fd uintptr) {
				opErr = syscall.SetsockoptString(int(fd), syscall.SOL_SOCKET, syscall.SO_BINDTODEVICE, ethName)
			}
			if err := c.Control(fn); err != nil {
				return err
			}
			if opErr != nil {
				return opErr
			}
			return nil
		}
	}

	return &dialer
}
