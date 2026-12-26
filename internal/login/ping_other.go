//go:build !windows

package login

import (
	"os/exec"
	"runtime"

	"github.com/Mmx233/BitSrunLoginGo/tools"
)

func pingArgs(eth *tools.Eth, target string) []string {
	args := []string{"-n", "-c", "1"}
	if eth != nil {
		if runtime.GOOS == "linux" || runtime.GOOS == "android" {
			args = append(args, "-I", eth.Name)
		} else {
			args = append(args, "-S", eth.IP().String())
		}
	}
	return append(args, target)
}

func runPing(cmd *exec.Cmd) error {
	return cmd.Run()
}
