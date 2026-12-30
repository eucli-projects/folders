//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

const (
	testJobObjectExtendedLimitInfoClass = 9
	testJobObjectLimitBreakawayOK       = 0x00000800
	testJobObjectLimitKillOnJobClose    = 0x00002000
	testProcessSynchronize              = 0x00100000
	testProcessQueryLimitedInfo         = 0x1000
	testProcessSetQuota                 = 0x0100
	testHandleFlagInherit               = 0x00000001
)

var (
	testKernel32               = syscall.NewLazyDLL("kernel32.dll")
	testProcCreateJobObjectW   = testKernel32.NewProc("CreateJobObjectW")
	testProcSetInfoJobObject   = testKernel32.NewProc("SetInformationJobObject")
	testProcAssignProcessToJob = testKernel32.NewProc("AssignProcessToJobObject")
	testProcTerminateJobObject = testKernel32.NewProc("TerminateJobObject")
	testProcIsProcessInJob     = testKernel32.NewProc("IsProcessInJob")
	testProcSetHandleInfo      = testKernel32.NewProc("SetHandleInformation")
)

type testJobBasicLimitInfo struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type testIOCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type testJobExtendedLimitInfo struct {
	BasicLimitInformation testJobBasicLimitInfo
	IoInfo                testIOCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

type systemOpenHelperReport struct {
	PID           int      `json:"pid"`
	CWD           string   `json:"cwd"`
	LeakedEnvKeys []string `json:"leakedEnvKeys"`
}

func TestSystemOpenHelperProcess(t *testing.T) {
	args := helperArgsAfterSeparator(os.Args)
	if len(args) == 0 {
		return
	}

	switch args[0] {
	case "launcher":
		if len(args) < 6 {
			t.Fatalf("invalid launcher helper args: %v", args)
		}
		goFile, reportFile, stopFile, errFile, targetDir := args[1], args[2], args[3], args[4], args[5]
		nextMode := "target"
		if len(args) >= 7 && args[6] != "" {
			nextMode = args[6]
		}
		if !waitForFileExists(goFile, 10*time.Second) {
			_ = os.WriteFile(errFile, []byte("timed out waiting for go signal"), 0o644)
			os.Exit(2)
		}
		cmd := systemOpenCommand{
			Name: os.Args[0],
			Args: []string{
				"-test.run=^TestSystemOpenHelperProcess$",
				"--",
				nextMode,
				reportFile,
				stopFile,
			},
			Dir: targetDir,
		}
		if err := cmd.start(); err != nil {
			_ = os.WriteFile(errFile, []byte(err.Error()), 0o644)
			os.Exit(3)
		}
		// 保持运行，模拟仍在运行中的 folders-backend，等待被模拟宿主 Job 终结。
		waitForFileExists(stopFile, 30*time.Second)
		os.Exit(0)

	case "relay":
		// 模拟 Windows rundll32/FileProtocolHandler：以普通方式派生最终目标软件后立刻退出。
		if len(args) < 3 {
			t.Fatalf("invalid relay helper args: %v", args)
		}
		reportFile, stopFile := args[1], args[2]
		grandchild := exec.Command(
			os.Args[0],
			"-test.run=^TestSystemOpenHelperProcess$",
			"--",
			"target",
			reportFile,
			stopFile,
		)
		if err := grandchild.Start(); err != nil {
			os.Exit(5)
		}
		_ = grandchild.Process.Release()
		os.Exit(0)

	case "target":
		if len(args) < 3 {
			t.Fatalf("invalid target helper args: %v", args)
		}
		reportFile, stopFile := args[1], args[2]
		cwd, _ := os.Getwd()
		sensitiveKeys := []string{
			"FW_APP_SESSION_TOKEN",
			"FW_APP_DATA_DIR",
			"FOLDERS_DATA_DIR",
			"WEBVIEW2_USER_DATA_FOLDER",
		}
		leaked := make([]string, 0)
		for _, key := range sensitiveKeys {
			if _, ok := os.LookupEnv(key); ok {
				leaked = append(leaked, key)
			}
		}
		report := systemOpenHelperReport{
			PID:           os.Getpid(),
			CWD:           cwd,
			LeakedEnvKeys: leaked,
		}
		if err := writeJSON(reportFile, report); err != nil {
			os.Exit(4)
		}
		waitForFileExists(stopFile, 30*time.Second)
		os.Exit(0)
	}
}

func TestSystemOpenCommandSurvivesHostJobTermination(t *testing.T) {
	t.Run("direct-child", func(t *testing.T) {
		assertOpenedProcessSurvivesHostJob(t, "target")
	})
	t.Run("relayed-grandchild", func(t *testing.T) {
		assertOpenedProcessSurvivesHostJob(t, "relay")
	})
}

func assertOpenedProcessSurvivesHostJob(t *testing.T, launchedMode string) {
	t.Helper()
	tempDir := t.TempDir()
	launcherDir := filepath.Join(tempDir, "launcher-cwd")
	targetDir := filepath.Join(tempDir, "target-cwd")
	if err := os.MkdirAll(launcherDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}

	goFile := filepath.Join(tempDir, "go.signal")
	reportFile := filepath.Join(tempDir, "target-report.json")
	stopFile := filepath.Join(tempDir, "target-stop.signal")
	errFile := filepath.Join(tempDir, "launch-error.txt")

	hostJob := createTestJob(t, testJobObjectLimitKillOnJobClose|testJobObjectLimitBreakawayOK)
	jobClosed := false
	t.Cleanup(func() {
		if !jobClosed {
			_, _, _ = testProcTerminateJobObject.Call(uintptr(hostJob), 1)
			_ = syscall.CloseHandle(hostJob)
		}
	})

	launcher := exec.Command(
		os.Args[0],
		"-test.run=^TestSystemOpenHelperProcess$",
		"--",
		"launcher",
		goFile,
		reportFile,
		stopFile,
		errFile,
		targetDir,
		launchedMode,
	)
	launcher.Dir = launcherDir
	launcher.Env = append(
		os.Environ(),
		"FW_APP_SESSION_TOKEN=secret-session-token",
		"FW_APP_DATA_DIR="+filepath.Join(tempDir, "fw-data"),
		"FOLDERS_DATA_DIR="+filepath.Join(tempDir, "folders-data"),
		"WEBVIEW2_USER_DATA_FOLDER="+filepath.Join(tempDir, "webview2"),
	)
	if err := launcher.Start(); err != nil {
		t.Fatalf("start simulated folders backend failed: %v", err)
	}
	assignPIDToJob(t, hostJob, launcher.Process.Pid)

	if err := os.WriteFile(goFile, []byte("go"), 0o644); err != nil {
		t.Fatal(err)
	}

	report := waitForHelperReport(t, reportFile, errFile, 10*time.Second)
	targetHandle := openTestProcessHandle(t, report.PID)
	t.Cleanup(func() {
		_ = os.WriteFile(stopFile, []byte("stop"), 0o644)
		if !waitProcessExit(targetHandle, 3*time.Second) {
			_ = syscall.TerminateProcess(targetHandle, 1)
			_ = waitProcessExit(targetHandle, 3*time.Second)
		}
		_ = syscall.CloseHandle(targetHandle)
	})

	// 宿主 Job 终结前，直接向内核核验目标进程已不在宿主 Job 容器内。
	if isProcessInJob(t, targetHandle, hostJob) {
		t.Fatalf("opened target process (pid=%d) is still trapped inside simulated host job", report.PID)
	}

	// 模拟 Fast Window 停止插件或关闭宿主：强杀宿主 Job 并关闭句柄。
	if r1, _, err := testProcTerminateJobObject.Call(uintptr(hostJob), 1); r1 == 0 {
		t.Fatalf("TerminateJobObject failed: %v", err)
	}
	_ = syscall.CloseHandle(hostJob)
	jobClosed = true
	_ = launcher.Wait()

	// 核心契约：宿主 Job 终结后，被 Folders 打开的目标进程必须继续独立存活。
	if waitProcessExit(targetHandle, 300*time.Millisecond) {
		t.Fatalf("opened target process (pid=%d) was killed when simulated host job terminated", report.PID)
	}

	if len(report.LeakedEnvKeys) > 0 {
		t.Fatalf("opened target process inherited private app/host env vars: %v", report.LeakedEnvKeys)
	}
	if !strings.EqualFold(filepath.Clean(report.CWD), filepath.Clean(targetDir)) {
		t.Fatalf("expected opened target workdir %q (isolated from launcher %q), got %q", targetDir, launcherDir, report.CWD)
	}

	// 验证目标进程不仅句柄仍存，还能继续响应外部信号优雅退出。
	if err := os.WriteFile(stopFile, []byte("stop"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !waitProcessExit(targetHandle, 5*time.Second) {
		t.Fatalf("opened target process (pid=%d) did not exit gracefully after stop signal", report.PID)
	}
	var exitCode uint32
	if err := syscall.GetExitCodeProcess(targetHandle, &exitCode); err != nil {
		t.Fatalf("GetExitCodeProcess failed: %v", err)
	}
	if exitCode != 0 {
		t.Fatalf("expected target process graceful exit code 0, got %d", exitCode)
	}
}

func TestSystemOpenCommandSucceedsInsideNoBreakawayJob(t *testing.T) {
	tempDir := t.TempDir()
	goFile := filepath.Join(tempDir, "go.signal")
	reportFile := filepath.Join(tempDir, "target-report.json")
	stopFile := filepath.Join(tempDir, "target-stop.signal")
	errFile := filepath.Join(tempDir, "launch-error.txt")

	restrictedJob := createTestJob(t, testJobObjectLimitKillOnJobClose)
	t.Cleanup(func() {
		_, _, _ = testProcTerminateJobObject.Call(uintptr(restrictedJob), 1)
		_ = syscall.CloseHandle(restrictedJob)
	})

	launcher := exec.Command(
		os.Args[0],
		"-test.run=^TestSystemOpenHelperProcess$",
		"--",
		"launcher",
		goFile,
		reportFile,
		stopFile,
		errFile,
		tempDir,
	)
	if err := launcher.Start(); err != nil {
		t.Fatalf("start launcher in restricted job failed: %v", err)
	}
	assignPIDToJob(t, restrictedJob, launcher.Process.Pid)

	if err := os.WriteFile(goFile, []byte("go"), 0o644); err != nil {
		t.Fatal(err)
	}

	report := waitForHelperReport(t, reportFile, errFile, 10*time.Second)
	if report.PID <= 0 {
		t.Fatalf("expected launched target process pid > 0, got %+v", report)
	}
	_ = os.WriteFile(stopFile, []byte("stop"), 0o644)
	_, _, _ = testProcTerminateJobObject.Call(uintptr(restrictedJob), 1)
	_ = launcher.Wait()
}

func TestSystemOpenCommandDoesNotInheritParentHandles(t *testing.T) {
	tempDir := t.TempDir()
	reportFile := filepath.Join(tempDir, "target-report.json")
	stopFile := filepath.Join(tempDir, "target-stop.signal")

	var readHandle, writeHandle syscall.Handle
	sa := syscall.SecurityAttributes{
		Length:        uint32(unsafe.Sizeof(syscall.SecurityAttributes{})),
		InheritHandle: 1,
	}
	if err := syscall.CreatePipe(&readHandle, &writeHandle, &sa, 0); err != nil {
		t.Fatalf("CreatePipe failed: %v", err)
	}
	// 仅保留 writeHandle 可继承，模拟父进程可继承的管道/锁句柄。
	if r1, _, err := testProcSetHandleInfo.Call(uintptr(readHandle), testHandleFlagInherit, 0); r1 == 0 {
		_ = syscall.CloseHandle(readHandle)
		_ = syscall.CloseHandle(writeHandle)
		t.Fatalf("SetHandleInformation failed: %v", err)
	}
	readFile := os.NewFile(uintptr(readHandle), "inherit-check-read")
	t.Cleanup(func() { _ = readFile.Close() })

	cmd := systemOpenCommand{
		Name: os.Args[0],
		Args: []string{
			"-test.run=^TestSystemOpenHelperProcess$",
			"--",
			"target",
			reportFile,
			stopFile,
		},
	}
	if err := cmd.start(); err != nil {
		_ = syscall.CloseHandle(writeHandle)
		t.Fatalf("start target failed: %v", err)
	}

	report := waitForHelperReport(t, reportFile, "", 10*time.Second)
	targetHandle := openTestProcessHandle(t, report.PID)
	t.Cleanup(func() {
		_ = os.WriteFile(stopFile, []byte("stop"), 0o644)
		if !waitProcessExit(targetHandle, 3*time.Second) {
			_ = syscall.TerminateProcess(targetHandle, 1)
			_ = waitProcessExit(targetHandle, 3*time.Second)
		}
		_ = syscall.CloseHandle(targetHandle)
	})

	// 父进程关闭写端后，若子进程未继承该句柄，读端应立即收到 EOF。
	if err := syscall.CloseHandle(writeHandle); err != nil {
		t.Fatalf("close write handle failed: %v", err)
	}

	eofCh := make(chan error, 1)
	go func() {
		buf := make([]byte, 1)
		_, err := readFile.Read(buf)
		eofCh <- err
	}()

	select {
	case err := <-eofCh:
		if !errors.Is(err, io.EOF) {
			t.Fatalf("expected io.EOF from pipe after closing parent write handle, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("opened target process (pid=%d) inherited parent's write handle and blocked EOF", report.PID)
	}
}

func TestSystemOpenCommandFailsFastOnMissingExecutable(t *testing.T) {
	missingExe := filepath.Join(t.TempDir(), "does-not-exist-folders-open.exe")
	err := (systemOpenCommand{Name: missingExe}).start()
	if err == nil {
		t.Fatalf("expected missing executable %q to fail", missingExe)
	}
}

func helperArgsAfterSeparator(args []string) []string {
	for i, arg := range args {
		if arg == "--" {
			return args[i+1:]
		}
	}
	return nil
}

func createTestJob(t *testing.T, limitFlags uint32) syscall.Handle {
	t.Helper()
	r1, _, err := testProcCreateJobObjectW.Call(0, 0)
	if r1 == 0 {
		t.Fatalf("CreateJobObjectW failed: %v", err)
	}
	job := syscall.Handle(r1)
	var info testJobExtendedLimitInfo
	info.BasicLimitInformation.LimitFlags = limitFlags
	r2, _, setErr := testProcSetInfoJobObject.Call(
		uintptr(job),
		testJobObjectExtendedLimitInfoClass,
		uintptr(unsafe.Pointer(&info)),
		unsafe.Sizeof(info),
	)
	if r2 == 0 {
		_ = syscall.CloseHandle(job)
		t.Fatalf("SetInformationJobObject failed: %v", setErr)
	}
	return job
}

func assignPIDToJob(t *testing.T, job syscall.Handle, pid int) {
	t.Helper()
	procHandle, err := syscall.OpenProcess(syscall.PROCESS_TERMINATE|testProcessSetQuota|testProcessQueryLimitedInfo, false, uint32(pid))
	if err != nil {
		t.Fatalf("OpenProcess(pid=%d) failed: %v", pid, err)
	}
	defer func() { _ = syscall.CloseHandle(procHandle) }()

	if r1, _, assignErr := testProcAssignProcessToJob.Call(uintptr(job), uintptr(procHandle)); r1 == 0 {
		t.Fatalf("AssignProcessToJobObject(pid=%d) failed: %v", pid, assignErr)
	}

	var inJob int32
	if r1, _, queryErr := testProcIsProcessInJob.Call(uintptr(procHandle), uintptr(job), uintptr(unsafe.Pointer(&inJob))); r1 == 0 || inJob == 0 {
		t.Fatalf("expected process pid=%d to be in simulated job (inJob=%d, err=%v)", pid, inJob, queryErr)
	}
}

func openTestProcessHandle(t *testing.T, pid int) syscall.Handle {
	t.Helper()
	handle, err := syscall.OpenProcess(syscall.PROCESS_TERMINATE|testProcessSynchronize|testProcessQueryLimitedInfo, false, uint32(pid))
	if err != nil {
		t.Fatalf("OpenProcess(target pid=%d) failed: %v", pid, err)
	}
	return handle
}

func isProcessInJob(t *testing.T, procHandle syscall.Handle, job syscall.Handle) bool {
	t.Helper()
	var inJob int32
	if r1, _, err := testProcIsProcessInJob.Call(uintptr(procHandle), uintptr(job), uintptr(unsafe.Pointer(&inJob))); r1 == 0 {
		t.Fatalf("IsProcessInJob failed: %v", err)
	}
	return inJob != 0
}

func waitProcessExit(handle syscall.Handle, timeout time.Duration) bool {
	ms := uint32(timeout / time.Millisecond)
	event, err := syscall.WaitForSingleObject(handle, ms)
	return err == nil && event == syscall.WAIT_OBJECT_0
}

func waitForFileExists(path string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func waitForHelperReport(t *testing.T, reportFile string, errFile string, timeout time.Duration) systemOpenHelperReport {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if errFile != "" {
			if rawErr, err := os.ReadFile(errFile); err == nil {
				t.Fatalf("launcher helper failed: %s", strings.TrimSpace(string(rawErr)))
			}
		}
		if raw, err := os.ReadFile(reportFile); err == nil {
			var report systemOpenHelperReport
			if decodeErr := json.Unmarshal(raw, &report); decodeErr == nil && report.PID > 0 {
				return report
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for helper report %s (errFile=%s)", reportFile, fmt.Sprint(errFile))
	return systemOpenHelperReport{}
}
