package login

import (
	"bytes"
	"errors"
	"os/exec"
	"strconv"
	"syscall"

	"github.com/Mmx233/BitSrunLoginGo/internal/config"
	"github.com/Mmx233/BitSrunLoginGo/tools"
)

func pingArgs(eth *tools.Eth, target string) []string {
	args := []string{"-4", "-n", "1", "-w", strconv.FormatInt(config.Timeout.Milliseconds(), 10)}
	if eth != nil {
		args = append(args, "-S", eth.IP().String())
	}
	return append(args, target)
}

func runPing(cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return err
	}
	// Windows ping 在收到“目标主机不可达”时也可能返回 0。
	if !bytes.Contains(out, []byte("TTL=")) {
		return errors.New("未收到 IPv4 Echo 回复")
	}
	return nil
}
