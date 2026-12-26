package tools

import (
	"net"
	"regexp"
	"strings"

	log "github.com/sirupsen/logrus"
)

type Eth struct {
	Name string
	Addr net.Addr
}

func (eth Eth) IP() net.IP {
	if tcp, ok := eth.Addr.(*net.TCPAddr); ok {
		return tcp.IP
	}
	return net.ParseIP(eth.Addr.String())
}

// ConvertInterface 当没有 ipv4 地址时 eth 可能为 nil
func ConvertInterface(logger log.FieldLogger, eth net.Interface) (*Eth, error) {
	addresses, err := eth.Addrs()
	if err != nil {
		return nil, err
	}
	for _, addr := range addresses {
		if strings.Contains(addr.String(), ".") {
			var ip *net.TCPAddr
			ip, err = net.ResolveTCPAddr("tcp", strings.Split(addr.String(), "/")[0]+":0")
			if err != nil {
				logger.Warnln(eth.Name+" ip解析失败：", err)
				continue
			}
			return &Eth{
				Name: eth.Name,
				Addr: ip,
			}, nil
		}
	}
	return nil, nil
}

func GetInterfaceAddr(logger log.FieldLogger, regexpStr string) ([]Eth, error) {
	reg, err := regexp.Compile(regexpStr)
	if err != nil {
		logger.Fatalln("interfaces设置异常，无法解析: ", err)
	}
	return matchingInterfaces(logger, reg, false)
}

// ActiveInterfaces 与单次登录的区别是排除已关闭但仍保留 IP 的网卡。
func ActiveInterfaces(logger log.FieldLogger, reg *regexp.Regexp) ([]Eth, error) {
	return matchingInterfaces(logger, reg, true)
}

func matchingInterfaces(logger log.FieldLogger, reg *regexp.Regexp, activeOnly bool) ([]Eth, error) {
	var result []Eth
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, eth := range interfaces {
		if reg.MatchString(eth.Name) && (!activeOnly || eth.Flags&net.FlagUp != 0) {
			cEth, err := ConvertInterface(logger, eth)
			if err != nil {
				logger.Warnln(eth.Name+" 网卡地址获取失败: ", err)
				continue
			}

			if cEth != nil {
				result = append(result, *cEth)
			}
		} else if !activeOnly {
			logger.Debugf("网卡 %s 不匹配", eth.Name)
		}
	}

	if !activeOnly {
		logger.Debugln("有效匹配网卡：", result)
		if len(result) == 0 {
			logger.Warnln("没有扫描到有效匹配网卡")
		}
	}

	return result, nil
}
