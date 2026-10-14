// Package bridge owns the private NDJSON process used for XKit integration.
package bridge

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"
)

const ProtocolVersion = 1
const UpstreamRevision = "d802c719e43fb2d66a7c7879f7dff75bfdd96a27"
const maxRequestBytes = 16 * 1024
const maxResponseBytes = 1024 * 1024

type Error struct{ Code, Message string }

func (e *Error) Error() string { return e.Code + ": " + e.Message }

var (
	ErrUnavailable = &Error{"BRIDGE_NOT_AVAILABLE", "bridge недоступен"}
	ErrClosed      = &Error{"BRIDGE_CLOSED", "bridge остановлен"}
	ErrExited      = &Error{"BRIDGE_EXITED", "bridge завершился"}
	ErrProtocol    = &Error{"BRIDGE_PROTOCOL_ERROR", "некорректный ответ bridge"}
	ErrVersion     = &Error{"BRIDGE_INCOMPATIBLE", "несовместимая версия bridge"}
	ErrBusy        = &Error{"BRIDGE_BUSY", "слишком много запросов bridge"}
)

type Info struct {
	ProtocolVersion  int             `json:"protocol_version"`
	UpstreamRevision string          `json:"upstream_revision"`
	Capabilities     map[string]bool `json:"capabilities"`
}

type Event struct {
	Generation uint64
	Name       string
	Params     json.RawMessage
}

type Options struct {
	Args             []string
	Env              []string
	HandshakeTimeout time.Duration
	CloseTimeout     time.Duration
	MaxPending       int
}

type Client struct {
	bin     string
	opts    Options
	startMu sync.Mutex
	mu      sync.Mutex
	current *session
	gen     uint64
	nextID  atomic.Int64
	events  chan Event
}

type reply struct {
	data json.RawMessage
	err  error
}

type writeRequest struct {
	ctx  context.Context
	data []byte
}

type session struct {
	cmd         *exec.Cmd
	stdin       io.WriteCloser
	stdout      *os.File
	cancel      context.CancelFunc
	generation  uint64
	done        chan struct{}
	processDone chan struct{}
	writes      chan writeRequest
	once        sync.Once
	mu          sync.Mutex
	pending     map[int64]chan reply
	failure     error
	ready       bool
	info        Info
}

func New(bin string, opts Options) *Client {
	opts.Args = append([]string(nil), opts.Args...)
	if opts.Env != nil {
		opts.Env = append([]string{}, opts.Env...)
	}
	if opts.HandshakeTimeout <= 0 {
		opts.HandshakeTimeout = 5 * time.Second
	}
	if opts.CloseTimeout <= 0 {
		opts.CloseTimeout = time.Second
	}
	if opts.MaxPending <= 0 {
		opts.MaxPending = 64
	}
	return &Client{bin: bin, opts: opts, events: make(chan Event, 64)}
}

func (c *Client) Events() <-chan Event { return c.events }

// Start's context owns the process. Use a server lifetime context, not the
// deadline of an individual RPC. Calls have independent cancellation.
func (c *Client) Start(ctx context.Context) (Info, error) {
	if err := ctx.Err(); err != nil {
		return Info{}, err
	}
	c.startMu.Lock()
	defer c.startMu.Unlock()
	c.mu.Lock()
	if s := c.current; s != nil {
		s.mu.Lock()
		ready, info := s.ready, s.info
		s.mu.Unlock()
		if ready {
			c.mu.Unlock()
			return cloneInfo(info), nil
		}
	}
	c.mu.Unlock()
	if c.bin == "" {
		return Info{}, ErrUnavailable
	}
	if err := ctx.Err(); err != nil {
		return Info{}, err
	}
	c.Close()
	processCtx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(processCtx, c.bin, c.opts.Args...)
	cmd.Env = c.opts.Env
	cmd.Stderr = io.Discard // Raw native output never enters core logs.
	if err := prepareProcess(cmd); err != nil {
		cancel()
		return Info{}, err
	}
	cmd.Cancel = func() error { return killProcessTree(cmd) }
	cmd.WaitDelay = c.opts.CloseTimeout
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return Info{}, ErrUnavailable
	}
	stdout, childOutput, err := os.Pipe()
	if err != nil {
		cancel()
		stdin.Close()
		return Info{}, ErrUnavailable
	}
	cmd.Stdout = childOutput
	s := &session{cmd: cmd, stdin: stdin, stdout: stdout, cancel: cancel,
		done: make(chan struct{}), processDone: make(chan struct{}),
		writes: make(chan writeRequest, c.opts.MaxPending), pending: make(map[int64]chan reply)}
	c.mu.Lock()
	c.gen++
	s.generation = c.gen
	if err := cmd.Start(); err != nil {
		c.mu.Unlock()
		cancel()
		stdin.Close()
		stdout.Close()
		childOutput.Close()
		return Info{}, ErrUnavailable
	}
	c.current = s
	c.mu.Unlock()
	childOutput.Close()
	go func() { _ = cmd.Wait(); close(s.processDone) }()
	go c.read(s)
	go c.write(s)
	bootstrap, stop := context.WithTimeout(ctx, c.opts.HandshakeTimeout)
	defer stop()
	var info Info
	if err := c.call(bootstrap, s, "bridge.ping", nil, &info); err != nil {
		c.finish(s, err)
		c.closeSession(s)
		return Info{}, err
	}
	if info.ProtocolVersion != ProtocolVersion || info.UpstreamRevision != UpstreamRevision {
		c.finish(s, ErrVersion)
		c.closeSession(s)
		return Info{}, ErrVersion
	}
	c.mu.Lock()
	if c.current != s {
		c.mu.Unlock()
		return Info{}, ErrExited
	}
	s.mu.Lock()
	s.info, s.ready = info, true
	s.mu.Unlock()
	c.mu.Unlock()
	return cloneInfo(info), nil
}

func cloneInfo(info Info) Info {
	capabilities := make(map[string]bool, len(info.Capabilities))
	for key, value := range info.Capabilities {
		capabilities[key] = value
	}
	info.Capabilities = capabilities
	return info
}

func (c *Client) Call(ctx context.Context, method string, params any, result any) error {
	c.mu.Lock()
	s := c.current
	c.mu.Unlock()
	if s == nil {
		return ErrClosed
	}
	s.mu.Lock()
	ready := s.ready
	s.mu.Unlock()
	if !ready {
		return ErrClosed
	}
	return c.call(ctx, s, method, params, result)
}

func (c *Client) call(ctx context.Context, s *session, method string, params any, result any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	id := c.nextID.Add(1)
	data, err := json.Marshal(struct {
		ID     int64  `json:"id"`
		Method string `json:"method"`
		Params any    `json:"params,omitempty"`
	}{id, method, params})
	if err != nil || len(data) > maxRequestBytes {
		return ErrProtocol
	}
	data = append(data, '\n')
	answer := make(chan reply, 1)
	s.mu.Lock()
	if s.failure != nil {
		err := s.failure
		s.mu.Unlock()
		return err
	}
	if len(s.pending) >= c.opts.MaxPending {
		s.mu.Unlock()
		return ErrBusy
	}
	s.pending[id] = answer
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.pending, id); s.mu.Unlock() }()
	select {
	case s.writes <- writeRequest{ctx, data}:
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		return c.failure(s)
	}
	select {
	case response := <-answer:
		if response.err != nil {
			return response.err
		}
		if result != nil && json.Unmarshal(response.data, result) != nil {
			return ErrProtocol
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *Client) write(s *session) {
	for {
		select {
		case <-s.done:
			return
		case request := <-s.writes:
			if request.ctx.Err() != nil {
				continue
			}
			if _, err := s.stdin.Write(request.data); err != nil {
				c.finish(s, ErrExited)
				return
			}
		}
	}
}

func (c *Client) read(s *session) {
	defer s.stdout.Close()
	scanner := bufio.NewScanner(s.stdout)
	scanner.Buffer(make([]byte, 4096), maxResponseBytes)
	for scanner.Scan() {
		var frame struct {
			ID     *int64          `json:"id"`
			OK     *bool           `json:"ok"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code string `json:"code"`
			} `json:"error"`
			Event  string          `json:"event"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(scanner.Bytes(), &frame) != nil {
			c.finish(s, ErrProtocol)
			return
		}
		if frame.Event != "" {
			c.mu.Lock()
			current := c.current == s
			c.mu.Unlock()
			if !current {
				continue
			}
			select {
			case c.events <- Event{s.generation, frame.Event, frame.Params}:
			default:
				c.finish(s, &Error{"BRIDGE_BACKPRESSURE", "очередь событий bridge переполнена"})
				return
			}
			continue
		}
		if frame.ID == nil || frame.OK == nil || (*frame.OK && (len(frame.Result) == 0 || frame.Error != nil)) || (!*frame.OK && (frame.Error == nil || len(frame.Result) > 0)) {
			c.finish(s, ErrProtocol)
			return
		}
		s.mu.Lock()
		answer := s.pending[*frame.ID]
		delete(s.pending, *frame.ID)
		s.mu.Unlock()
		if answer == nil {
			continue
		} // Late response to an expired call.
		response := reply{data: frame.Result}
		if !*frame.OK {
			if frame.Error == nil {
				c.finish(s, ErrProtocol)
				answer <- reply{err: ErrProtocol}
				return
			}
			response.err = safeRemoteError(frame.Error.Code)
		}
		answer <- response
	}
	if scanner.Err() != nil {
		c.finish(s, ErrProtocol)
	} else {
		c.finish(s, ErrExited)
	}
}

func safeRemoteError(code string) error {
	messages := map[string]string{
		"BRIDGE_BUSY": "bridge занят", "BRIDGE_INVALID_REQUEST": "некорректный запрос bridge",
		"BRIDGE_UNKNOWN_METHOD": "метод bridge не поддерживается", "BRIDGE_INTERNAL": "операция bridge не выполнена",
		"CANCELLED": "операция отменена", "DEVICE_NOT_FOUND": "телефон по USB не найден",
		"DEVICE_SELECTION_REQUIRED": "для проверки оставьте один телефон по USB",
		"DEVICE_LOCKED":             "разблокируйте телефон", "DEVICE_NOT_PAIRED": "подтвердите доверие компьютеру",
		"DEVICE_CONNECTION_FAILED": "не удалось открыть сервисы телефона",
		"ENV_MISSING_DEVICE_STACK": "не удалось подключиться к стеку Apple USB",
	}
	if message, ok := messages[code]; ok {
		return &Error{code, message}
	}
	return &Error{"BRIDGE_REMOTE_ERROR", "операция bridge не выполнена"}
}

func (c *Client) failure(s *session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failure != nil {
		return s.failure
	}
	return ErrClosed
}

func (c *Client) finish(s *session, err error) {
	s.once.Do(func() {
		s.mu.Lock()
		s.failure = err
		for id, answer := range s.pending {
			answer <- reply{err: err}
			delete(s.pending, id)
		}
		s.mu.Unlock()
		close(s.done)
		c.mu.Lock()
		if c.current == s {
			c.current = nil
		}
		c.mu.Unlock()
		s.stdin.Close()
		s.cancel()
	})
}

func (c *Client) closeSession(s *session) {
	_ = s.stdin.Close()
	timer := time.NewTimer(c.opts.CloseTimeout)
	defer timer.Stop()
	select {
	case <-s.processDone:
	case <-timer.C:
		_ = killProcessTree(s.cmd)
		<-s.processDone
	}
	c.finish(s, ErrClosed)
}

func (c *Client) Close() {
	c.mu.Lock()
	s := c.current
	c.current = nil
	c.mu.Unlock()
	if s != nil {
		c.closeSession(s)
	}
}

// DomainError returns only an allowlisted code/message for an RPC boundary.
func DomainError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	if errors.Is(err, context.Canceled) {
		return &Error{"CANCELLED", "операция отменена"}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{"BRIDGE_TIMEOUT", "bridge не ответил вовремя"}
	}
	return &Error{"BRIDGE_INTERNAL", "операция bridge не выполнена"}
}
