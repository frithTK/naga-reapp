package apple

import (
	"context"
	"fmt"
	"strings"
	"time"

	rerr "restore/core/errors"
	"restore/core/execx"
)

type loginSession struct {
	ctx      context.Context
	email    string
	password string
	cancel   context.CancelFunc
}

type LoginStart struct {
	State string `json:"state"` // "needs_2fa" | "logged_in"
	*Account
}

func (c *Client) Login(ctx context.Context, email, password string) (*LoginStart, error) {
	if email == "" || password == "" {
		return nil, rerr.New(rerr.BadCredentials, "нужны почта и пароль")
	}
	release, err := c.mutateSession(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	c.mu.Lock()
	if c.login != nil {
		c.mu.Unlock()
		return nil, rerr.New(rerr.Internal, "вход уже выполняется")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	sess := &loginSession{ctx: ctx, email: email, password: password, cancel: cancel}
	c.login = sess
	c.setSessionPending(true)
	c.mu.Unlock()
	context.AfterFunc(ctx, func() { c.finishLogin(sess) })

	c.emit("auth.stage", map[string]any{
		"stage":   "sap",
		"message": "тянем библиотеки подписи Apple, это нормально",
	})
	if c.Log != nil {
		c.Log.Info("auth.login started")
	}

	start, err := c.loginAttempt(ctx, email, password, "")
	if err != nil || (start != nil && start.State == "logged_in") {
		c.finishLogin(sess)
	}
	if start != nil && start.State == "needs_2fa" {
		c.emit("auth.needs_2fa", map[string]any{
			"message": "Apple отклонила вход. Если пришёл код — введите его; если кода нет — проверьте пароль.",
		})
	}
	return start, err
}

func (c *Client) SubmitCode(ctx context.Context, code string) (*Account, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, rerr.New(rerr.Needs2FA, "нужен код из сообщения Apple")
	}
	release, err := c.mutateSession(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	c.mu.Lock()
	sess := c.login
	c.mu.Unlock()
	if sess == nil || sess.email == "" || sess.password == "" {
		return nil, rerr.New(rerr.Internal, "нет активного входа, ожидающего код")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(sess.ctx, cancel)
	defer stop()
	if sess.ctx.Err() != nil {
		cancel()
	}

	start, err := c.loginAttempt(ctx, sess.email, sess.password, code)
	if err != nil {
		return nil, err
	}
	c.finishLogin(sess)
	if start.Account != nil {
		return start.Account, nil
	}
	return c.Status(ctx)
}

func (c *Client) loginAttempt(ctx context.Context, email, password, authCode string) (*LoginStart, error) {
	return c.loginWithRetries(ctx, email, password, authCode, []time.Duration{10 * time.Second, 20 * time.Second})
}

func (c *Client) loginWithRetries(ctx context.Context, email, password, authCode string, delays []time.Duration) (*LoginStart, error) {
	rest := []string{"--non-interactive", "auth", "login", "--email", email, "--password", password}
	if authCode != "" {
		rest = append(rest, "--auth-code", authCode)
	}
	for attempt := 0; ; attempt++ {
		var res execx.Result
		err := c.StoreQ.Do(ctx, func() error {
			res = execx.Run(ctx, c.Bin, c.storeArgs(true, rest...), c.storeOpts(execx.Options{
				Timeout: 10 * time.Minute,
				Setpgid: true, WaitDelay: time.Second,
				OnStderr: c.forwardAuthStage,
				OnStdout: c.forwardAuthStage,
			}))
			return nil
		})
		if err != nil || ctx.Err() != nil {
			return nil, rerr.New(rerr.Cancelled, "вход отменён")
		}
		start, err := classifyLogin(res, authCode != "")
		if err == nil {
			if c.Log != nil {
				c.Log.Info("auth.login result", "attempt", attempt+1, "state", start.State)
			}
			return start, nil
		}
		mapped, ok := err.(*rerr.E)
		if c.Log != nil && ok {
			// Log the classification only: tool output can contain credentials.
			c.Log.Warn("auth.login failed", "attempt", attempt+1, "code", mapped.Code)
		}
		if !ok || mapped.Code != rerr.AppleAuthUnavailable || attempt >= len(delays) {
			return nil, err
		}
		delay := delays[attempt]
		c.emit("auth.stage", map[string]any{
			"stage":   "retry",
			"message": fmt.Sprintf("Apple не вернула ответ. Повторяем вход через %d с (попытка %d из %d).", int(delay.Seconds()), attempt+2, len(delays)+1),
		})
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, rerr.New(rerr.Cancelled, "вход отменён")
		case <-timer.C:
		}
	}
}

func classifyLogin(res execx.Result, hadAuthCode bool) (*LoginStart, error) {
	combined := res.Combined()
	if res.Code == 0 {
		acc, err := parseAccount(res.Stdout)
		if err != nil || acc == nil {
			acc, err = parseAccount(combined)
		}
		if err != nil || acc == nil {
			acc = &Account{LoggedIn: true}
		} else {
			acc.LoggedIn = acc.Email != ""
		}
		return &LoginStart{State: "logged_in", Account: acc}, nil
	}
	mapped := rerr.MapApple(combined, rerr.AppleHint{IsLogin: true, HadAuthCode: hadAuthCode})
	if mapped != nil && mapped.Code == rerr.Needs2FA {
		return &LoginStart{State: "needs_2fa"}, nil
	}
	if mapped == nil {
		return nil, rerr.New(rerr.AppleServiceChanged, "магазин ответил так, как ядро ещё не умеет разбирать").
			WithRaw(rerr.Redact(combined))
	}
	return nil, mapped
}

func (c *Client) CancelLogin() {
	c.mu.Lock()
	sess := c.login
	c.login = nil
	c.setSessionPending(false)
	c.mu.Unlock()
	if sess == nil {
		return
	}
	if sess.cancel != nil {
		sess.cancel()
	}
}

func (c *Client) finishLogin(expected *loginSession) {
	c.mu.Lock()
	sess := c.login
	if sess == expected {
		c.login = nil
		c.setSessionPending(false)
	}
	c.mu.Unlock()
	if expected != nil && expected.cancel != nil {
		expected.cancel()
	}
}

func (c *Client) forwardAuthStage(text string) {
	switch {
	case strings.Contains(text, "SAP session established"):
		c.emit("auth.stage", map[string]any{"stage": "sap_done", "message": "подпись SAP готова"})
	case strings.Contains(text, "using cached Apple SAP"):
		c.emit("auth.stage", map[string]any{"stage": "sap_cache", "message": "берём кэш библиотек Apple"})
	case strings.Contains(text, "sending auth request"):
		c.emit("auth.stage", map[string]any{"stage": "authenticate", "message": "отправляем вход в Apple"})
	case strings.Contains(text, "Logged in"):
		c.emit("auth.stage", map[string]any{"stage": "ok", "message": "вход выполнен"})
	}
}
