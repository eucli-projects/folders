//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

const (
	winCreateNewProcessGroup  uint32 = 0x00000200
	winCreateBreakawayFromJob uint32 = 0x01000000
)

var procIsProcessInJob = kernel32DLL.NewProc("IsProcessInJob")

// startDetachedSystemCommand 以完全脱离宿主生命周期的方式启动外部打开命令：
//   - 携带 CREATE_BREAKAWAY_FROM_JOB | CREATE_NEW_PROCESS_GROUP：破壁脱离宿主 Job 容器与父进程组，
//     确保用户打开的文件、软件与网址在插件或宿主停止/重启/退出后继续独立存活；
//   - 设置 NoInheritHandles: true：阻止外部程序继承侧车管道或数据目录锁句柄；
//   - 启动成功后立即 Release() 释放父进程侧 OS 进程句柄。
//
// 仅当系统明确返回 ERROR_ACCESS_DENIED 且当前进程位于未开放 BREAKAWAY_OK 的外层受限 Job 内时，
// 记录诊断说明并仅移除破壁标志位重试（保留新进程组、不继承句柄、独立工作目录与净化环境）。
func startDetachedSystemCommand(name string, args []string, dir string, env []string) error {
	detachedFlags := winCreateBreakawayFromJob | winCreateNewProcessGroup
	err := launchWindowsDetachedCommand(name, args, dir, env, detachedFlags)
	if err == nil {
		return nil
	}
	if !errors.Is(err, syscall.ERROR_ACCESS_DENIED) || !currentProcessInAnyJob() {
		return err
	}
	_, _ = fmt.Fprintf(
		os.Stderr,
		"[folders] outer job policy denied CREATE_BREAKAWAY_FROM_JOB for %q; retrying without job breakaway\n",
		name,
	)
	return launchWindowsDetachedCommand(name, args, dir, env, winCreateNewProcessGroup)
}

func launchWindowsDetachedCommand(name string, args []string, dir string, env []string, creationFlags uint32) error {
	cmd := exec.Command(name, args...)
	cmd.Env = env
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags:    creationFlags,
		NoInheritHandles: true,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func currentProcessInAnyJob() bool {
	procHandle, err := syscall.GetCurrentProcess()
	if err != nil {
		return false
	}
	var inJob int32
	r1, _, _ := procIsProcessInJob.Call(uintptr(procHandle), 0, uintptr(unsafe.Pointer(&inJob)))
	return r1 != 0 && inJob != 0
}
