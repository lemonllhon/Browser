package backend

import (
	"bufio"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	browserStderrTailMaxLines = 40
	browserStderrTailMaxBytes = 4 * 1024
	// 进程退出后等待 stderr 读取端排空缓冲数据的窗口。缓冲数据可读时读取端在
	// 微秒级完成并到达 EOF，此窗口几乎不产生等待；仅当后代进程仍持有 stderr
	// 写端（无法到达 EOF）时才等满窗口，用于兜底关闭读端，保证 waitDone 不被
	// 孤儿句柄无限延迟。
	browserStderrDrainGraceWindow = time.Second
)

type browserProcessExitResult struct {
	Err        error
	StderrTail string
}

type browserProcessMonitor struct {
	cmd *exec.Cmd
	// stderrPipe 是交给子进程的写端；stderr 是 monitor 自有的读端。
	// cmd.Stderr 为 *os.File 时，os/exec 原样透传该文件：不注册进
	// parentIOPipes、不生成拷贝 goroutine，因此 cmd.Wait() 在进程退出时
	// 立即返回且永远不会关闭读端。若改用 cmd.StderrPipe()，Wait() 会在
	// 进程退出的瞬间关闭读端并丢弃管道缓冲中尚未读出的数据（Windows 上
	// 必然丢弃），与捕获 goroutine 形成丢失 stderr 的竞态。
	stderrPipe *os.File
	stderr     *os.File
	stderrTail *tailTextBuffer
	stderrDone chan struct{}
	waitDone   chan struct{}

	closeStderrOnce sync.Once

	mu        sync.Mutex
	result    browserProcessExitResult
	debugPort int
}

func newBrowserProcessMonitor(cmd *exec.Cmd) (*browserProcessMonitor, error) {
	if cmd == nil {
		return nil, fmt.Errorf("browser command is nil")
	}
	if cmd.Stderr != nil {
		return nil, fmt.Errorf("browser stderr capture conflicts with existing cmd.Stderr")
	}

	stderrRead, stderrWrite, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = stderrWrite

	return &browserProcessMonitor{
		cmd:        cmd,
		stderrPipe: stderrWrite,
		stderr:     stderrRead,
		stderrTail: newTailTextBuffer(browserStderrTailMaxLines, browserStderrTailMaxBytes),
		stderrDone: make(chan struct{}),
		waitDone:   make(chan struct{}),
	}, nil
}

func (m *browserProcessMonitor) Start() {
	// 父进程侧的写端副本已随 cmd.Start 复制进子进程，必须立即关闭，
	// 否则子进程全部退出后读端也永远等不到 EOF。
	m.stderrPipe.Close()
	m.stderrPipe = nil

	go m.captureStderr()
	go m.waitForExit()
}

func (m *browserProcessMonitor) Done() <-chan struct{} {
	return m.waitDone
}

func (m *browserProcessMonitor) HasExited() bool {
	select {
	case <-m.waitDone:
		return true
	default:
		return false
	}
}

func (m *browserProcessMonitor) Result() browserProcessExitResult {
	<-m.waitDone

	m.mu.Lock()
	defer m.mu.Unlock()
	return m.result
}

func (m *browserProcessMonitor) Wait() error {
	return m.Result().Err
}

func (m *browserProcessMonitor) DebugPort() (int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.debugPort <= 0 {
		return 0, false
	}
	return m.debugPort, true
}

func (m *browserProcessMonitor) SetDebugPort(port int) {
	if port <= 0 {
		return
	}

	m.mu.Lock()
	if m.debugPort <= 0 {
		m.debugPort = port
	}
	m.mu.Unlock()
}

func (m *browserProcessMonitor) closeStderrRead() {
	m.closeStderrOnce.Do(func() {
		_ = m.stderr.Close()
	})
}

func (m *browserProcessMonitor) captureStderr() {
	defer close(m.stderrDone)
	defer m.closeStderrRead()

	scanner := bufio.NewScanner(m.stderr)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		m.stderrTail.Append(line)
		if port, ok := parseBrowserDebugPortFromStderrLine(line); ok {
			m.SetDebugPort(port)
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, os.ErrClosed) {
		// os.ErrClosed 是 waitForExit 排空窗口超时后的主动兜底关闭，
		// 属于正常终止；记录它反而会以 "[stderr read error]" 行顶掉
		// Detail() 中真正的末行错误输出。
		m.stderrTail.Append(fmt.Sprintf("[stderr read error] %v", err))
	}
}

func (m *browserProcessMonitor) waitForExit() {
	err := m.cmd.Wait()

	// 进程已退出，给读取端一个排空管道缓冲的窗口。缓冲数据总是立即可读，
	// 正常情况下读取端在窗口内完成并到达 EOF；仅当 stderr 写端被后代进程
	// 持有（无 EOF）时才等满窗口。
	select {
	case <-m.stderrDone:
	case <-time.After(browserStderrDrainGraceWindow):
	}
	// 兜底关闭读端：即使写端句柄被孤儿后代进程持有，waitDone 也能及时关闭，
	// 维持「直接子进程退出即上报」的时序语义。
	m.closeStderrRead()
	<-m.stderrDone

	m.mu.Lock()
	m.result = browserProcessExitResult{
		Err:        err,
		StderrTail: m.stderrTail.String(),
	}
	m.mu.Unlock()
	close(m.waitDone)
}

type tailTextBuffer struct {
	maxLines int
	maxBytes int

	mu         sync.Mutex
	lines      []string
	totalBytes int
}

func newTailTextBuffer(maxLines int, maxBytes int) *tailTextBuffer {
	if maxLines <= 0 {
		maxLines = 1
	}
	if maxBytes <= 0 {
		maxBytes = 1024
	}

	return &tailTextBuffer{
		maxLines: maxLines,
		maxBytes: maxBytes,
	}
}

func (b *tailTextBuffer) Append(line string) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return
	}
	if len(trimmed) > b.maxBytes {
		trimmed = trimmed[len(trimmed)-b.maxBytes:]
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.lines = append(b.lines, trimmed)
	b.totalBytes += len(trimmed) + 1
	for len(b.lines) > b.maxLines || b.totalBytes > b.maxBytes {
		if len(b.lines) == 0 {
			b.totalBytes = 0
			break
		}
		b.totalBytes -= len(b.lines[0]) + 1
		b.lines = b.lines[1:]
	}
}

func (b *tailTextBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Join(b.lines, "\n")
}

func parseBrowserDebugPortFromStderrLine(line string) (int, bool) {
	const marker = "DevTools listening on "

	idx := strings.Index(line, marker)
	if idx < 0 {
		return 0, false
	}

	rawURL := strings.TrimSpace(line[idx+len(marker):])
	if rawURL == "" {
		return 0, false
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return 0, false
	}

	port, err := strconv.Atoi(parsed.Port())
	if err != nil || port <= 0 {
		return 0, false
	}
	return port, true
}
