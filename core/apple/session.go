package apple

import (
	"context"
	"strings"
	"sync"

	"restore/core/downloads"
	rerr "restore/core/errors"
)

var ErrAccountBusy = rerr.New("ACCOUNT_BUSY", "аккаунт занят загрузкой, установкой или входом; дождитесь завершения или отмените операцию")

// SessionLease pins the shared ipatool session. Multiple devices may use the
// same account; login/logout fail promptly while a lease exists. No queue or
// device lock is held while waiting for a user to enter an authentication code.
type SessionLease struct {
	client *Client
	email  string
	once   sync.Once
}

func (l *SessionLease) Email() string { return l.email }
func (l *SessionLease) Release() {
	l.once.Do(func() {
		l.client.sessionMu.Lock()
		l.client.sessionUsers--
		l.client.sessionMu.Unlock()
	})
}
func (l *SessionLease) Check(ctx context.Context) error {
	account, err := l.client.Status(ctx)
	if err != nil {
		return err
	}
	if account == nil || !account.LoggedIn || !downloads.AllowInstall(l.email, account.Email) {
		return rerr.New("ACCOUNT_MISMATCH_LIBRARY", "войдите в аккаунт, который скачал этот пакет")
	}
	return nil
}

// Empty expected means capture the current account for a download. Imports
// bypass this method entirely. The lease is acquired before the status command
// so there is no gap between identifying the account and preventing mutation.
func (c *Client) HoldSession(ctx context.Context, expected string) (*SessionLease, error) {
	if err := ctx.Err(); err != nil {
		return nil, rerr.New(rerr.Cancelled, "операция отменена")
	}
	c.sessionMu.Lock()
	if c.sessionMutating || c.sessionPending {
		c.sessionMu.Unlock()
		return nil, ErrAccountBusy
	}
	c.sessionUsers++
	c.sessionMu.Unlock()
	lease := &SessionLease{client: c}
	account, err := c.Status(ctx)
	if err == nil && (account == nil || !account.LoggedIn || strings.TrimSpace(account.Email) == "") {
		err = rerr.New(rerr.NotLoggedIn, "войдите в Apple Account")
	}
	if err == nil && !downloads.AllowInstall(expected, account.Email) {
		err = rerr.New("ACCOUNT_MISMATCH_LIBRARY", "войдите в аккаунт, который скачал этот пакет")
	}
	if err != nil {
		lease.Release()
		return nil, err
	}
	lease.email = strings.TrimSpace(account.Email)
	return lease, nil
}

func (c *Client) mutateSession(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, rerr.New(rerr.Cancelled, "операция отменена")
	}
	c.sessionMu.Lock()
	defer c.sessionMu.Unlock()
	if c.sessionUsers != 0 || c.sessionMutating {
		return nil, ErrAccountBusy
	}
	c.sessionMutating = true
	return func() {
		c.sessionMu.Lock()
		c.sessionMutating = false
		c.sessionMu.Unlock()
	}, nil
}

func (c *Client) setSessionPending(pending bool) {
	c.sessionMu.Lock()
	c.sessionPending = pending
	c.sessionMu.Unlock()
}
