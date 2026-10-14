// Package jobs owns durable install intent. It never automatically replays an
// operation after a restart and never persists passwords or native output.
package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"regexp"
	"time"

	"restore/core/devices"
	"restore/core/downloads"
	rerr "restore/core/errors"
)

type Stage string

const (
	Created     Stage = "created"
	Preparing   Stage = "preparing"
	Checking    Stage = "checking"
	Connecting  Stage = "connecting"
	Installing  Stage = "installing"
	Verifying   Stage = "verifying"
	Done        Stage = "done"
	Failed      Stage = "failed"
	Cancelled   Stage = "cancelled"
	Interrupted Stage = "interrupted"
)

func (s Stage) Terminal() bool { return s == Done || s == Failed || s == Cancelled || s == Interrupted }

type Request struct {
	JobID     string            `json:"job_id"`
	UDID      string            `json:"udid"`
	IPA       string            `json:"ipa_path"`
	Bundle    string            `json:"bundle_id,omitempty"`
	SHA256    string            `json:"sha256,omitempty"`
	Transport devices.Transport `json:"transport,omitempty"`
}
type RunRequest struct {
	UDID, IPA, Bundle, SHA256 string
	Transport                 devices.Transport
	File                      *os.File
}
type Hooks struct {
	Stage        func(Stage) error
	BeforeEffect func() error
	Confirmed    func() error
}
type Runner func(context.Context, RunRequest, Hooks) (*devices.InstallResult, error)
type Authorization struct {
	Check   func(context.Context) error
	Release func()
}
type Authorize func(context.Context, downloads.Sidecar) (Authorization, error)
type Reconciler func(context.Context, devices.Target, string) (Observation, error)

type Observation struct {
	Present         bool   `json:"present"`
	Version         string `json:"version,omitempty"`
	MatchesExpected bool   `json:"matches_expected"`
}
type Status struct {
	JobID           string                 `json:"job_id"`
	Generation      string                 `json:"generation"`
	Revision        uint64                 `json:"revision"`
	Stage           Stage                  `json:"stage"`
	Backend         string                 `json:"backend"`
	Operation       string                 `json:"operation"`
	Transport       devices.Transport      `json:"transport,omitempty"`
	SHA256          string                 `json:"sha256,omitempty"`
	CancelRequested bool                   `json:"cancel_requested"`
	Effect          string                 `json:"effect"`
	Durable         bool                   `json:"durable"`
	CreatedAt       time.Time              `json:"created_at"`
	UpdatedAt       time.Time              `json:"updated_at"`
	Result          *devices.InstallResult `json:"result,omitempty"`
	Error           *rerr.E                `json:"error,omitempty"`
	Observation     *Observation           `json:"observation,omitempty"`
}

// Record is private to the protected journal. Target and paths never appear in
// public Status/events or in error messages.
type record struct {
	OriginGeneration string  `json:"origin_generation,omitempty"`
	Schema           int     `json:"schema"`
	Request          Request `json:"request"`
	Fingerprint      string  `json:"fingerprint"`
	Bundle           string  `json:"bundle,omitempty"`
	ExpectedVersion  string  `json:"expected_version,omitempty"`
	Snapshot         bool    `json:"snapshot"`
	Reconciled       bool    `json:"reconciled"`
	Status           Status  `json:"status"`
}

// Lowercase avoids distinct IDs aliasing one journal filename on Windows.
var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,127}$`)
var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func NewID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
func failure(code, message string) *rerr.E { return rerr.New(code, message) }

var (
	ErrStorage     = failure("INSTALL_JOURNAL_UNAVAILABLE", "не удалось сохранить состояние установки")
	ErrInvalidID   = failure("INVALID_JOB_ID", "укажите корректный ID задачи")
	ErrConflict    = failure("INSTALL_JOB_CONFLICT", "этот ID уже принадлежит другой установке")
	ErrNotFound    = failure("INSTALL_JOB_NOT_FOUND", "задача установки не найдена")
	ErrDeviceBusy  = failure("DEVICE_BUSY", "предыдущая установка на этот телефон ещё не завершена или требует сверки")
	ErrInterrupted = failure("INSTALL_INTERRUPTED", "установка прервана; результат на телефоне требует проверки")
)

func safeFailure(err error) *rerr.E {
	if e, ok := err.(*rerr.E); ok {
		messages := map[string]string{
			rerr.Cancelled: "установка отменена", rerr.InvalidPath: "пакет недоступен или находится вне библиотеки",
			rerr.DeviceNotFound: "телефон не подключён", rerr.DeviceLocked: "разблокируйте телефон",
			rerr.DeviceNotPaired: "подтвердите доверие компьютеру", rerr.IncompatibleOS: "эта версия приложения несовместима с iOS",
			rerr.EnvMissingDeviceStack: "стек Apple USB недоступен", rerr.DiskFull: "недостаточно места",
			rerr.InstallFailed: "установка не выполнена", rerr.AccountMismatchOnDevice: "аккаунт приложения не совпадает с аккаунтом телефона",
			"ACCOUNT_MISMATCH_LIBRARY": "войдите в аккаунт, который скачал этот пакет",
			"ACCOUNT_BUSY":             "аккаунт занят; дождитесь завершения или отмените операцию",
			rerr.NotLoggedIn:           "войдите в аккаунт, который скачал этот пакет",
			"IPA_CHANGED":              "пакет изменился во время подготовки", "INSTALL_JOURNAL_UNAVAILABLE": ErrStorage.Message,
			"INSTALL_INTERRUPTED":          ErrInterrupted.Message,
			"DEVICE_TRANSPORT_UNAVAILABLE": "выбранное соединение с iPhone недоступно",
			"INVALID_TRANSPORT":            "выберите USB или Wi-Fi",
		}
		if message, ok := messages[e.Code]; ok {
			return failure(e.Code, message)
		}
	}
	return failure(rerr.InstallFailed, "установка не выполнена")
}
