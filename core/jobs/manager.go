package jobs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"restore/core/devices"
	"restore/core/downloads"
	rerr "restore/core/errors"
)

type Options struct {
	Library   string
	Run       Runner
	Authorize Authorize
	Reconcile Reconciler
	Emit      func(Status)
	Timeout   time.Duration
	MaxJobs   int
	MaxActive int
}
type job struct {
	request     Request
	record      record
	cancel      context.CancelFunc
	done        chan struct{}
	reconciling bool
}
type Manager struct {
	closeOnce   sync.Once
	mu          sync.Mutex
	ctx         context.Context
	cancel      context.CancelFunc
	journal     *journal
	library     *os.Root
	libraryInfo os.FileInfo
	opts        Options
	generation  string
	jobs        map[string]*job
	devices     map[string]*job
	wg          sync.WaitGroup
	closed      bool
	active      int
	eventMu     sync.Mutex
	progress    map[string]Status
	terminal    []Status
	kick        chan struct{}
}

func New(owner context.Context, root string, opts Options) (*Manager, error) {
	if opts.Library == "" || opts.Run == nil {
		return nil, ErrStorage
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 12 * time.Minute
	}
	if opts.MaxJobs <= 0 {
		opts.MaxJobs = 2048
	}
	if opts.MaxActive <= 0 {
		opts.MaxActive = 8
	}
	journal, err := openJournal(root)
	if err != nil {
		return nil, err
	}
	library, err := os.OpenRoot(opts.Library)
	if err != nil {
		journal.close()
		return nil, ErrStorage
	}
	libraryOK := false
	defer func() {
		if !libraryOK {
			library.Close()
		}
	}()
	libraryInfo, err := library.Stat(".")
	if err != nil {
		journal.close()
		return nil, ErrStorage
	}
	records, err := journal.load(opts.MaxJobs)
	if err != nil {
		journal.close()
		return nil, err
	}
	generation, err := NewID()
	if err != nil {
		journal.close()
		return nil, ErrStorage
	}
	ctx, cancel := context.WithCancel(owner)
	m := &Manager{ctx: ctx, cancel: cancel, journal: journal, opts: opts, generation: generation, jobs: map[string]*job{}, devices: map[string]*job{}, progress: map[string]Status{}, kick: make(chan struct{}, 1)}
	m.library, m.libraryInfo = library, libraryInfo
	for _, r := range records {
		if r.OriginGeneration == "" {
			r.OriginGeneration = r.Status.Generation
		}
		r.Status.Generation = generation
		if !r.Status.Stage.Terminal() {
			r.Status.Stage = Interrupted
			r.Status.Error = cloneError(ErrInterrupted)
			r.Status.Revision++
			r.Status.UpdatedAt = time.Now().UTC()
			if err := journal.save(r); err != nil {
				cancel()
				journal.close()
				return nil, err
			}
		}
		if r.Status.Error != nil {
			r.Status.Error = safeFailure(r.Status.Error)
		}
		j := &job{record: r, request: r.Request, done: make(chan struct{})}
		close(j.done)
		m.jobs[r.Request.JobID] = j
		if r.Status.Stage == Interrupted && r.Status.Effect != "none" && !r.Reconciled {
			if m.devices[r.Request.UDID] != nil {
				cancel()
				journal.close()
				return nil, ErrStorage
			}
			m.devices[r.Request.UDID] = j
		}
	}
	if opts.Emit != nil {
		go m.events()
	}
	libraryOK = true
	return m, nil
}

func normalize(req Request) (Request, string, error) {
	if !idPattern.MatchString(req.JobID) {
		return req, "", ErrInvalidID
	}
	if req.UDID == "" || len(req.UDID) > 128 || strings.ContainsAny(req.UDID, "\x00\r\n") || len(req.Bundle) > 256 || len(req.IPA) > 4096 || req.IPA == "" {
		return req, "", failure(rerr.InvalidPath, "некорректная цель или пакет установки")
	}
	if req.SHA256 != "" && !digestPattern.MatchString(req.SHA256) {
		return req, "", failure(rerr.InvalidPath, "некорректный digest пакета")
	}
	if err := (devices.Target{UDID: req.UDID, Transport: req.Transport}).Validate(); err != nil {
		return req, "", err
	}
	abs, err := filepath.Abs(req.IPA)
	if err != nil {
		return req, "", failure(rerr.InvalidPath, "некорректный путь пакета")
	}
	req.IPA = filepath.Clean(abs)
	data, _ := json.Marshal(req)
	sum := sha256.Sum256(data)
	return req, hex.EncodeToString(sum[:]), nil
}
func (m *Manager) Begin(ctx context.Context, request Request) (Status, error) {
	if err := ctx.Err(); err != nil {
		return Status{}, err
	}
	req, fp, err := normalize(request)
	if err != nil {
		return Status{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.ctx.Err() != nil {
		return Status{}, ErrStorage
	}
	if old := m.jobs[req.JobID]; old != nil {
		if old.record.Fingerprint != fp {
			return Status{}, ErrConflict
		}
		return cloneStatus(old.record.Status), nil
	}
	if len(m.jobs) >= m.opts.MaxJobs {
		return Status{}, failure("INSTALL_JOB_LIMIT", "журнал установок заполнен")
	}
	if m.devices[req.UDID] != nil {
		return Status{}, ErrDeviceBusy
	}
	if m.active >= m.opts.MaxActive {
		return Status{}, failure("INSTALL_QUEUE_BUSY", "слишком много активных установок")
	}
	source, err := m.openSource(req.IPA)
	if err != nil {
		return Status{}, err
	}
	now := time.Now().UTC()
	r := record{Schema: 1, OriginGeneration: m.generation, Request: req, Fingerprint: fp, Status: Status{JobID: req.JobID, Generation: m.generation, Revision: 1, Stage: Created, Operation: "install", Backend: "go-ios", Transport: req.Transport, Effect: "none", Durable: true, CreatedAt: now, UpdatedAt: now}}
	if err := m.journal.save(r); err != nil {
		source.Close()
		return Status{}, err
	}
	jobCtx, cancel := context.WithTimeout(m.ctx, m.opts.Timeout)
	j := &job{record: r, request: req, cancel: cancel, done: make(chan struct{})}
	m.jobs[req.JobID] = j
	m.devices[req.UDID] = j
	m.notifyLocked(r.Status)
	m.wg.Add(1)
	m.active++
	go m.run(jobCtx, j, source)
	return cloneStatus(r.Status), nil
}
func (m *Manager) Status(id string) (Status, error) {
	if !idPattern.MatchString(id) {
		return Status{}, ErrInvalidID
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.jobs[id]
	if j == nil {
		return Status{}, ErrNotFound
	}
	return cloneStatus(j.record.Status), nil
}
func (m *Manager) List() []Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Status, 0, len(m.jobs))
	for _, j := range m.jobs {
		out = append(out, cloneStatus(j.record.Status))
	}
	return out
}
func (m *Manager) Cancel(id string) (Status, error) {
	if !idPattern.MatchString(id) {
		return Status{}, ErrInvalidID
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.jobs[id]
	if j == nil {
		return Status{}, ErrNotFound
	}
	if j.record.Status.Stage.Terminal() || j.record.Status.CancelRequested {
		return cloneStatus(j.record.Status), nil
	}
	next := j.record
	next.Status.CancelRequested = true
	if err := m.commitLocked(j, next); err != nil {
		return Status{}, err
	}
	j.cancel()
	return cloneStatus(j.record.Status), nil
}
func (m *Manager) Wait(ctx context.Context, id string) (Status, error) {
	m.mu.Lock()
	j := m.jobs[id]
	m.mu.Unlock()
	if j == nil {
		return Status{}, ErrNotFound
	}
	select {
	case <-j.done:
		return m.Status(id)
	case <-ctx.Done():
		return Status{}, failure("INSTALL_WAIT_INTERRUPTED", "ожидание прервано; проверьте состояние задачи по ID")
	}
}
func (m *Manager) Close() {
	m.closeOnce.Do(func() {
		m.mu.Lock()
		if m.closed {
			m.mu.Unlock()
			return
		}
		m.closed = true
		m.cancel()
		m.mu.Unlock()
		m.wg.Wait()
		m.library.Close()
		m.journal.close()
	})
}

func cloneError(e *rerr.E) *rerr.E {
	if e == nil {
		return nil
	}
	copy := *e
	return &copy
}
func cloneStatus(s Status) Status {
	s.Error = cloneError(s.Error)
	if s.Result != nil {
		r := *s.Result
		s.Result = &r
	}
	if s.Observation != nil {
		o := *s.Observation
		s.Observation = &o
	}
	return s
}
func (m *Manager) commitLocked(j *job, next record) error {
	next.Status.Durable = true
	next.Status.Revision = j.record.Status.Revision + 1
	next.Status.UpdatedAt = time.Now().UTC()
	if err := m.journal.save(next); err != nil {
		return err
	}
	j.record = next
	m.notifyLocked(next.Status)
	return nil
}

// An explicit legacy retry may perform a read-only reconciliation first. This
// never starts or resumes the interrupted operation.
func (m *Manager) ReconcileDevice(ctx context.Context, udid string) error {
	m.mu.Lock()
	j := m.devices[udid]
	if j == nil {
		m.mu.Unlock()
		return nil
	}
	if j.record.Status.Stage != Interrupted {
		m.mu.Unlock()
		return ErrDeviceBusy
	}
	id := j.request.JobID
	m.mu.Unlock()
	_, err := m.Reconcile(ctx, id)
	return err
}
func (m *Manager) stage(ctx context.Context, j *job, stage Stage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if j.record.Status.Stage == stage {
		return nil
	}
	allowed := map[Stage]int{Created: 0, Preparing: 1, Checking: 2, Connecting: 3, Installing: 4, Verifying: 5}
	from, a := allowed[j.record.Status.Stage]
	to, b := allowed[stage]
	if !a || !b || to < from {
		return failure(rerr.Internal, "некорректная стадия установки")
	}
	next := j.record
	next.Status.Stage = stage
	return m.commitLocked(j, next)
}
func (m *Manager) beforeEffect(ctx context.Context, j *job, gate func(context.Context) error, snapshot *installSnapshot) error {
	if gate != nil {
		if err := gate(ctx); err != nil {
			return err
		}
	}
	m.mu.Lock()
	digest := j.record.Status.SHA256
	m.mu.Unlock()
	if err := snapshot.verify(ctx, digest); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if j.record.Status.CancelRequested {
		return context.Canceled
	}
	if j.record.Status.Effect != "none" {
		return ErrConflict
	}
	next := j.record
	next.Status.Stage = Installing
	next.Status.Effect = "intent"
	return m.commitLocked(j, next) // Must succeed before the backend command starts.
}
func (m *Manager) confirmed(j *job) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if j.record.Status.Effect != "intent" {
		return ErrConflict
	}
	next := j.record
	next.Status.Effect = "confirmed"
	next.Status.Stage = Verifying
	return m.commitLocked(j, next)
}
func (m *Manager) run(ctx context.Context, j *job, source *downloads.InstallSource) {
	defer m.wg.Done()
	defer close(j.done)
	defer j.cancel()
	defer source.Close()
	var result *devices.InstallResult
	var runErr error
	// A backend panic cannot leave a live process-local device claim forever.
	defer func() {
		if recover() != nil {
			runErr = failure(rerr.Internal, "операция установки завершилась с ошибкой")
		}
		m.finish(j, result, runErr)
	}()
	if runErr = m.stage(ctx, j, Preparing); runErr != nil {
		return
	}
	var gate func(context.Context) error
	if source.Sidecar.Email != "" && m.opts.Authorize == nil {
		runErr = failure("ACCOUNT_MISMATCH_LIBRARY", "не удалось проверить аккаунт владельца пакета")
		return
	}
	if m.opts.Authorize != nil {
		var authorization Authorization
		authorization, runErr = m.opts.Authorize(ctx, source.Sidecar)
		if runErr != nil {
			return
		}
		if authorization.Release != nil {
			defer authorization.Release()
		}
		gate = authorization.Check
		if gate != nil {
			if runErr = gate(ctx); runErr != nil {
				return
			}
		}
	}
	var digest, bundle, version string
	var snapshot *installSnapshot
	snapshot, digest, bundle, version, runErr = m.snapshot(ctx, j.request, source)
	if runErr != nil {
		return
	}
	defer snapshot.close()
	m.mu.Lock()
	next := j.record
	next.Snapshot = true
	next.Bundle = bundle
	next.ExpectedVersion = version
	next.Status.SHA256 = digest
	runErr = m.commitLocked(j, next)
	m.mu.Unlock()
	if runErr != nil {
		return
	}
	result, runErr = m.opts.Run(ctx, RunRequest{UDID: j.request.UDID, IPA: m.snapshotPath(j.request.JobID), File: snapshot.file, Bundle: bundle, SHA256: digest, Transport: j.request.Transport}, Hooks{
		Stage:        func(stage Stage) error { return m.stage(ctx, j, stage) },
		BeforeEffect: func() error { return m.beforeEffect(ctx, j, gate, snapshot) },
		Confirmed:    func() error { return m.confirmed(j) },
	})
	if ctx.Err() != nil && runErr == nil {
		m.mu.Lock()
		confirmed := j.record.Status.Effect == "confirmed"
		m.mu.Unlock()
		if !confirmed {
			runErr = ctx.Err()
		}
	}
}
func (m *Manager) finish(j *job, result *devices.InstallResult, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.active--
	next := j.record
	if err == nil && result != nil && result.OK && next.Status.Effect == "confirmed" {
		next.Status.Stage = Done
		copy := *result
		next.Status.Result = &copy
		next.Status.Error = nil
	} else if next.Status.Effect != "none" {
		next.Status.Stage = Interrupted
		next.Status.Error = cloneError(ErrInterrupted)
	} else if next.Status.CancelRequested || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		next.Status.Stage = Cancelled
		next.Status.Error = failure(rerr.Cancelled, "установка отменена до отправки команды")
	} else {
		next.Status.Stage = Failed
		next.Status.Error = safeFailure(err)
	}
	if saveErr := m.commitLocked(j, next); saveErr != nil {
		// Never acknowledge success if the terminal record could not be committed.
		next.Status.Stage = Interrupted
		next.Status.Error = cloneError(ErrStorage)
		next.Status.Result = nil
		next.Status.Durable = false
		next.Status.Revision = j.record.Status.Revision + 1
		next.Status.UpdatedAt = time.Now().UTC()
		j.record = next
		m.notifyLocked(next.Status)
	}
	if j.record.Status.Stage != Interrupted || j.record.Status.Effect == "none" {
		if m.devices[j.record.Request.UDID] == j {
			delete(m.devices, j.record.Request.UDID)
		}
	}
	if j.record.Status.Stage != Interrupted {
		m.cleanupSnapshot(j.record.Request.JobID)
	}
}

// Reconcile only observes the device. It preserves Interrupted and never turns
// a matching version into proof of a particular install, launch or user data.
func (m *Manager) Reconcile(ctx context.Context, id string) (Status, error) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return Status{}, ErrStorage
	}
	j := m.jobs[id]
	if j == nil {
		m.mu.Unlock()
		return Status{}, ErrNotFound
	}
	if j.record.Status.Stage != Interrupted || j.record.Status.Effect == "none" || j.record.Reconciled {
		out := cloneStatus(j.record.Status)
		m.mu.Unlock()
		return out, nil
	}
	if j.record.OriginGeneration != m.generation && !recoveredWorkerOwned {
		m.mu.Unlock()
		return Status{}, failure("INSTALL_WORKER_UNVERIFIED", "не подтверждена остановка предыдущего установщика")
	}
	select {
	case <-j.done:
	default:
		m.mu.Unlock()
		return Status{}, ErrDeviceBusy
	}
	if j.reconciling || m.opts.Reconcile == nil {
		m.mu.Unlock()
		return Status{}, ErrDeviceBusy
	}
	j.reconciling = true
	m.wg.Add(1)
	defer m.wg.Done()
	req, bundle, version := j.record.Request, j.record.Bundle, j.record.ExpectedVersion
	m.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	stop := context.AfterFunc(m.ctx, cancel)
	defer stop()
	defer cancel()
	observation, err := m.opts.Reconcile(ctx, devices.Target{UDID: req.UDID, Transport: req.Transport}, bundle)
	m.mu.Lock()
	defer m.mu.Unlock()
	j.reconciling = false
	if err != nil {
		return Status{}, safeFailure(err)
	}
	observation.MatchesExpected = observation.Present && version != "" && observation.Version == version
	next := j.record
	next.Reconciled = true
	next.Status.Observation = &observation
	if err := m.commitLocked(j, next); err != nil {
		return Status{}, err
	}
	if m.devices[req.UDID] == j {
		delete(m.devices, req.UDID)
	}
	return cloneStatus(j.record.Status), nil
}

// Progress is coalesced by job; one terminal transition per job is queued
// separately and cannot be displaced by progress. The journal bounds job count.
func (m *Manager) notifyLocked(status Status) {
	if m.opts.Emit == nil {
		return
	}
	m.eventMu.Lock()
	status = cloneStatus(status)
	if status.Stage.Terminal() {
		delete(m.progress, status.JobID)
		if status.Observation == nil {
			m.terminal = append(m.terminal, status)
		}
	} else {
		m.progress[status.JobID] = status
	}
	m.eventMu.Unlock()
	select {
	case m.kick <- struct{}{}:
	default:
	}
}
func (m *Manager) events() {
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-m.kick:
		}
		for {
			m.eventMu.Lock()
			var status Status
			found := false
			if len(m.terminal) > 0 {
				status = m.terminal[0]
				m.terminal[0] = Status{}
				m.terminal = m.terminal[1:]
				found = true
			} else {
				for id, value := range m.progress {
					status = value
					delete(m.progress, id)
					found = true
					break
				}
			}
			m.eventMu.Unlock()
			if !found {
				break
			}
			if m.ctx.Err() != nil {
				return
			}
			m.opts.Emit(status)
		}
	}
}
