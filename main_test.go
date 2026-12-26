package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const (
	envSingleInstanceHelper = "CARRYDOCK_SINGLE_INSTANCE_HELPER"
	envSingleInstanceName   = "CARRYDOCK_SINGLE_INSTANCE_NAME"
)

func TestSingleInstanceHelperProcess(t *testing.T) {
	if os.Getenv(envSingleInstanceHelper) != "1" {
		return
	}
	appName := os.Getenv(envSingleInstanceName)
	if !acquireSingleInstance(appName) {
		fmt.Println("REJECTED")
		_ = os.Stdout.Sync()
		os.Exit(0)
	}
	fmt.Println("LOCKED")
	_ = os.Stdout.Sync()
	_, _ = io.ReadAll(os.Stdin)
	os.Exit(0)
}

func startSingleInstanceHelper(t *testing.T, appName string) (cmd *exec.Cmd, stdin io.WriteCloser, firstLine string, stderr *bytes.Buffer) {
	t.Helper()

	cmd = exec.Command(os.Args[0], "-test.run=^TestSingleInstanceHelperProcess$")
	cmd.Env = append(os.Environ(),
		envSingleInstanceHelper+"=1",
		envSingleInstanceName+"="+appName,
	)

	var err error
	stdin, err = cmd.StdinPipe()
	if err != nil {
		t.Fatalf("stdin pipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	stderr = &bytes.Buffer{}
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})

	lineCh := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		reader := bufio.NewReader(stdout)
		line, readErr := reader.ReadString('\n')
		if readErr != nil && line == "" {
			errCh <- readErr
			return
		}
		lineCh <- strings.TrimSpace(line)
	}()

	select {
	case firstLine = <-lineCh:
	case readErr := <-errCh:
		_ = stdin.Close()
		_ = cmd.Wait()
		t.Fatalf("helper failed before reporting lock state: %v (stderr=%s)", readErr, stderr.String())
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("timed out waiting for helper stdout (stderr=%s)", stderr.String())
	}
	return cmd, stdin, firstLine, stderr
}

func waitCmdWithTimeout(t *testing.T, cmd *exec.Cmd, stdin io.Closer, stderr *bytes.Buffer) {
	t.Helper()
	if stdin != nil {
		_ = stdin.Close()
	}
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("helper exited with error: %v (stderr=%s)", err, stderr.String())
		}
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("timed out waiting for helper exit (stderr=%s)", stderr.String())
	}
}

func TestSingleInstanceLockPreventsSecondInstance(t *testing.T) {
	appName := fmt.Sprintf("CarryDock-Test-%d-%d", os.Getpid(), time.Now().UnixNano())

	// 1. 第一个实例成功获取单实例锁
	cmd1, stdin1, line1, stderr1 := startSingleInstanceHelper(t, appName)
	if line1 != "LOCKED" {
		waitCmdWithTimeout(t, cmd1, stdin1, stderr1)
		t.Fatalf("expected first instance to output LOCKED, got %q", line1)
	}

	// 2. 第一个实例存活期间，第二个实例应立即被拒绝并退出
	// 若宿主沙箱环境禁用本地 AF_UNIX 监听，则首实例无法接收转发连接，次实例会持续阻塞等待首实例释放文件锁。
	ipcBlocked := strings.Contains(stderr1.String(), "cannot hand their command line over")
	if ipcBlocked {
		cmd2 := exec.Command(os.Args[0], "-test.run=^TestSingleInstanceHelperProcess$")
		cmd2.Env = append(os.Environ(),
			envSingleInstanceHelper+"=1",
			envSingleInstanceName+"="+appName,
		)
		stdin2, err := cmd2.StdinPipe()
		if err != nil {
			t.Fatalf("stdin2 pipe: %v", err)
		}
		stdout2, err := cmd2.StdoutPipe()
		if err != nil {
			t.Fatalf("stdout2 pipe: %v", err)
		}
		stderr2 := &bytes.Buffer{}
		cmd2.Stderr = stderr2
		if err := cmd2.Start(); err != nil {
			t.Fatalf("start second helper: %v", err)
		}
		t.Cleanup(func() {
			if cmd2.Process != nil {
				_ = cmd2.Process.Kill()
			}
		})
		line2Ch := make(chan string, 1)
		go func() {
			line, _ := bufio.NewReader(stdout2).ReadString('\n')
			line2Ch <- strings.TrimSpace(line)
		}()
		select {
		case got := <-line2Ch:
			t.Fatalf("second instance should stay blocked while first holds lock, got %q", got)
		case <-time.After(300 * time.Millisecond):
		}
		// 释放第一个实例后，等待中的第二个实例应顺利接管单实例锁
		waitCmdWithTimeout(t, cmd1, stdin1, stderr1)
		select {
		case got := <-line2Ch:
			if got != "LOCKED" {
				t.Fatalf("expected second instance to output LOCKED after first exit, got %q", got)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for second instance to acquire lock after first exit (stderr=%s)", stderr2.String())
		}
		waitCmdWithTimeout(t, cmd2, stdin2, stderr2)
		return
	}

	ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel2()
	cmd2 := exec.CommandContext(ctx2, os.Args[0], "-test.run=^TestSingleInstanceHelperProcess$")
	cmd2.Env = append(os.Environ(),
		envSingleInstanceHelper+"=1",
		envSingleInstanceName+"="+appName,
	)
	out2, err2 := cmd2.CombinedOutput()
	if err2 != nil {
		t.Fatalf("expected second instance to exit cleanly with REJECTED, err=%v, output=%q, firstStderr=%q", err2, string(out2), stderr1.String())
	}
	if !strings.Contains(string(out2), "REJECTED") || strings.Contains(string(out2), "LOCKED") {
		t.Fatalf("expected second instance output REJECTED, got %q", string(out2))
	}

	// 3. 关闭第一个实例并确认释放锁
	waitCmdWithTimeout(t, cmd1, stdin1, stderr1)

	// 4. 第一个实例退出后，新实例应可重新获取锁（兼容重启与自动更新）
	cmd3, stdin3, line3, stderr3 := startSingleInstanceHelper(t, appName)
	if line3 != "LOCKED" {
		waitCmdWithTimeout(t, cmd3, stdin3, stderr3)
		t.Fatalf("expected third instance after exit to output LOCKED, got %q", line3)
	}
	waitCmdWithTimeout(t, cmd3, stdin3, stderr3)
}
