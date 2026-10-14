package rpc

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"sync"

	rerr "restore/core/errors"
)

type Handler func(ctx context.Context, params json.RawMessage) (any, error)

type Server struct {
	handlers map[string]Handler
	log      *slog.Logger

	mu  sync.Mutex
	out io.Writer

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func NewServer(log *slog.Logger) *Server {
	ctx, cancel := context.WithCancel(context.Background())
	if log == nil {
		log = slog.Default()
	}
	return &Server{
		handlers: make(map[string]Handler),
		log:      log,
		ctx:      ctx,
		cancel:   cancel,
	}
}

func (s *Server) Context() context.Context { return s.ctx }

func (s *Server) Stop() { s.cancel() }

func (s *Server) Handle(method string, h Handler) {
	s.handlers[method] = h
}

// Emit writes an event line to stdout. Safe to call from any goroutine.
func (s *Server) Emit(event string, params any) {
	s.write(Event{Event: event, Params: params})
}

func (s *Server) Serve(in io.Reader, out io.Writer) error {
	s.mu.Lock()
	s.out = out
	s.mu.Unlock()
	scanner := bufio.NewScanner(in)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 4*1024*1024)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytesTrimSpace(line)) == 0 {
			continue
		}
		cp := make([]byte, len(line))
		copy(cp, line)
		s.wg.Add(1)
		go func(raw []byte) {
			defer s.wg.Done()
			s.handleLine(raw)
		}(cp)
	}
	s.cancel()
	s.wg.Wait()
	if err := scanner.Err(); err != nil && err != io.EOF {
		return err
	}
	return nil
}

func (s *Server) handleLine(raw []byte) {
	defer func() {
		if rec := recover(); rec != nil {
			s.log.Error("handler panic", "panic", rec)
		}
	}()

	var req Request
	if err := json.Unmarshal(raw, &req); err != nil {
		s.write(Response{
			OK: false,
			Error: &Error{
				Code:    rerr.Internal,
				Message: "не удалось разобрать запрос",
				Raw:     rerr.Redact(string(raw)),
			},
		})
		return
	}
	h, ok := s.handlers[req.Method]
	if !ok {
		s.reply(req.ID, nil, &Error{
			Code:    rerr.Internal,
			Message: "неизвестный метод " + req.Method,
		})
		return
	}
	result, err := h(s.ctx, req.Params)
	if err != nil {
		s.reply(req.ID, nil, asRPCError(err))
		return
	}
	s.reply(req.ID, result, nil)
}

func (s *Server) reply(id json.RawMessage, result any, err *Error) {
	resp := Response{ID: id, OK: err == nil, Result: result, Error: err}
	s.write(resp)
}

func (s *Server) write(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		s.log.Error("marshal stdout", "err", err)
		return
	}
	b = append(b, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.out == nil {
		return
	}
	_, _ = s.out.Write(b)
}

func asRPCError(err error) *Error {
	if err == nil {
		return nil
	}
	if e, ok := err.(*Error); ok {
		e.Raw = rerr.Redact(e.Raw)
		e.Message = rerr.Redact(e.Message)
		return e
	}
	if e, ok := err.(*rerr.E); ok {
		return &Error{
			Code:      e.Code,
			Message:   rerr.Redact(e.Message),
			Hint:      e.Hint,
			Retryable: e.Retryable,
			Raw:       rerr.Redact(e.Raw),
		}
	}
	return &Error{Code: rerr.Internal, Message: rerr.Redact(err.Error())}
}

func bytesTrimSpace(b []byte) []byte {
	i, j := 0, len(b)
	for i < j && (b[i] == ' ' || b[i] == '\t' || b[i] == '\r' || b[i] == '\n') {
		i++
	}
	for j > i && (b[j-1] == ' ' || b[j-1] == '\t' || b[j-1] == '\r' || b[j-1] == '\n') {
		j--
	}
	return b[i:j]
}
