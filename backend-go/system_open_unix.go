//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// startDetachedSystemCommand 在独立新会话与新进程组中启动外部打开命令，
// 脱离父进程进程组与控制终端，避免宿主按 PGID 回收时误杀用户已打开的程序。
func startDetachedSystemCommand(name string, args []string, dir string, env []string) error {
	cmd := exec.Command(name, args...)
	cmd.Env = env
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid: true,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}
