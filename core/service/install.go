package service

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"sort"

	"restore/core/devices"
	"restore/core/downloads"
	rerr "restore/core/errors"
	"restore/core/jobs"
)

func (s *Service) initInstallJobs() {
	if s.Paths.StateDir == "" || s.Paths.IPADir == "" || s.Devices == nil {
		s.installJobsErr = jobs.ErrStorage
		return
	}
	s.InstallJobs, s.installJobsErr = jobs.New(s.RPC.Context(), filepath.Join(s.Paths.StateDir, "jobs"), jobs.Options{
		Library: s.Paths.IPADir,
		Run: func(ctx context.Context, req jobs.RunRequest, hooks jobs.Hooks) (*devices.InstallResult, error) {
			return s.Devices.Install(ctx, devices.InstallRequest{Target: devices.Target{UDID: req.UDID, Transport: req.Transport}, IPA: req.IPA, File: req.File, Bundle: req.Bundle}, &devices.InstallHooks{
				Stage:         func(stage string) error { return hooks.Stage(jobs.Stage(stage)) },
				BeforeCommand: hooks.BeforeEffect, CommandConfirmed: hooks.Confirmed,
			})
		},
		Authorize: s.installOwnership,
		Reconcile: func(ctx context.Context, target devices.Target, bundle string) (jobs.Observation, error) {
			apps, err := s.Devices.Apps(ctx, target, false)
			if err != nil {
				return jobs.Observation{}, err
			}
			for _, app := range apps {
				if app.BundleID == bundle {
					return jobs.Observation{Present: true, Version: app.Version}, nil
				}
			}
			return jobs.Observation{Present: false}, nil
		},
		Emit: func(status jobs.Status) {
			s.RPC.Emit("install.state", status)
			if message := installStageMessage(status.Stage); message != "" && !status.Stage.Terminal() {
				s.RPC.Emit("install.progress", map[string]any{"job_id": status.JobID, "generation": status.Generation, "revision": status.Revision, "message": message})
			}
		},
	})
}
func (s *Service) Close() {
	if s.InstallJobs != nil {
		s.InstallJobs.Close()
	}
	if s.AppleBridge != nil {
		s.AppleBridge.Close()
	}
}
func (s *Service) installEngine() (*jobs.Manager, error) {
	if s.installJobsErr != nil {
		return nil, s.installJobsErr
	}
	if s.InstallJobs == nil {
		return nil, jobs.ErrStorage
	}
	return s.InstallJobs, nil
}

func (s *Service) installOwnership(ctx context.Context, sidecar downloads.Sidecar) (jobs.Authorization, error) {
	if sidecar.Email == "" {
		return jobs.Authorization{}, nil
	}
	if s.Apple == nil {
		return jobs.Authorization{}, rerr.New("ACCOUNT_MISMATCH_LIBRARY", "войдите в аккаунт, который скачал этот пакет")
	}
	lease, err := s.Apple.HoldSession(ctx, sidecar.Email)
	if err != nil {
		return jobs.Authorization{}, err
	}
	return jobs.Authorization{Check: lease.Check, Release: lease.Release}, nil
}

func (s *Service) installBegin(ctx context.Context, params json.RawMessage) (any, error) {
	var req jobs.Request
	decoder := json.NewDecoder(bytes.NewReader(params))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		return nil, rerr.New(rerr.InvalidPath, "некорректные параметры установки")
	}
	engine, err := s.installEngine()
	if err != nil {
		return nil, err
	}
	return engine.Begin(ctx, req)
}

type installJobParams struct {
	JobID string `json:"job_id"`
}

func installID(params json.RawMessage) (string, error) {
	var p installJobParams
	if json.Unmarshal(params, &p) != nil {
		return "", jobs.ErrInvalidID
	}
	return p.JobID, nil
}
func (s *Service) installStatus(_ context.Context, params json.RawMessage) (any, error) {
	id, err := installID(params)
	if err != nil {
		return nil, err
	}
	engine, err := s.installEngine()
	if err != nil {
		return nil, err
	}
	return engine.Status(id)
}
func (s *Service) installCancel(_ context.Context, params json.RawMessage) (any, error) {
	id, err := installID(params)
	if err != nil {
		return nil, err
	}
	engine, err := s.installEngine()
	if err != nil {
		return nil, err
	}
	return engine.Cancel(id)
}
func (s *Service) installReconcile(ctx context.Context, params json.RawMessage) (any, error) {
	id, err := installID(params)
	if err != nil {
		return nil, err
	}
	engine, err := s.installEngine()
	if err != nil {
		return nil, err
	}
	return engine.Reconcile(ctx, id)
}
func (s *Service) installList(_ context.Context, _ json.RawMessage) (any, error) {
	engine, err := s.installEngine()
	if err != nil {
		return nil, err
	}
	list := engine.List()
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.After(list[j].CreatedAt) })
	return map[string]any{"jobs": list}, nil
}

func installStageMessage(stage jobs.Stage) string {
	switch stage {
	case jobs.Created:
		return "Установка принята"
	case jobs.Preparing:
		return "Готовим пакет к установке"
	case jobs.Checking:
		return "Проверяем пакет"
	case jobs.Connecting:
		return "Подключаемся к телефону"
	case jobs.Installing:
		return "Передаём и устанавливаем пакет на iPhone"
	case jobs.Verifying:
		return "Проверяем результат установки"
	}
	return ""
}
