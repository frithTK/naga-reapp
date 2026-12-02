package apple

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"restore/core/downloads"
	"restore/core/env"
	rerr "restore/core/errors"
	"restore/core/execx"
	ipa "restore/core/package"
)

type downloadJob struct {
	id           string
	cancel       context.CancelFunc
	cmd          *os.Process
	tmpPath      string
	dest         string
	expect       string
	accountEmail string
	lease        *SessionLease
	paused       bool
	done         chan struct{}
	interrupted  bool
}

type DownloadStart struct {
	JobID string `json:"job_id"`
}

type DownloadResult struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	BundleID string `json:"bundle_id,omitempty"`
	Version  string `json:"version,omitempty"`
	AppID    int64  `json:"app_id"`
}

// ClaimLicense takes a free app's license without downloading a build.
// A missing price is not free. A paid app is refused before any store command.
func (c *Client) ClaimLicense(ctx context.Context, appID int64, bundleID string, priceKnown bool, price float64) error {
	if !priceKnown || price != 0 || strings.TrimSpace(bundleID) == "" {
		return rerr.New(rerr.AppNotOwned, "нужна прежняя покупка")
	}
	res := c.storeRun(ctx, false, 2*time.Minute, "purchase", "--bundle-identifier", bundleID)
	if e, ok := res.Err.(*rerr.E); ok {
		return e
	}
	if res.Code == 0 || alreadyLicensed(res.Combined()) {
		return nil
	}
	return failStore(res)
}

func alreadyLicensed(out string) bool {
	lower := strings.ToLower(out)
	if strings.Contains(lower, "5002") {
		return false
	}
	return strings.Contains(lower, "license already exists")
}

func (c *Client) DownloadStart(parent context.Context, appID int64, versionID, outDir, expectVersion string) (*DownloadStart, error) {
	outDir = c.resolveDownloadDir(outDir)
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return nil, rerr.New(rerr.Internal, "не удалось создать каталог загрузки").WithRaw(err.Error())
	}
	if err := ensureFreeSpace(outDir, 1<<30); err != nil {
		return nil, err
	}

	lease, err := c.HoldSession(parent, "")
	if err != nil {
		return nil, err
	}
	started := false
	defer func() {
		if !started {
			lease.Release()
		}
	}()
	if !c.DownloadMu.TryLock() {
		return nil, rerr.New(rerr.Internal, "уже идёт другая загрузка")
	}
	defer func() {
		if !started {
			c.DownloadMu.Unlock()
		}
	}()
	c.mu.Lock()
	for id, j := range c.downloads {
		if j == nil {
			delete(c.downloads, id)
			continue
		}
		if j.interrupted {
			delete(c.downloads, id)
			continue
		}
		c.mu.Unlock()
		return nil, rerr.New(rerr.Internal, "уже идёт другая загрузка")
	}
	c.mu.Unlock()

	dest := destIPAPath(outDir, appID, versionID)
	// Never relabel an existing IPA or resume another account's partial package.
	if fileSize(dest) > 0 || fileSize(tmpIPAPath(dest)) > 0 {
		sidecar, err := downloads.ReadInstallSidecar(dest)
		if err != nil {
			return nil, err
		}
		if sidecar.Email == "" || !downloads.AllowInstall(sidecar.Email, lease.Email()) {
			return nil, rerr.New("ACCOUNT_MISMATCH_LIBRARY", "готовый или частичный пакет принадлежит другому аккаунту; выберите другой пакет")
		}
	}
	// Publish ownership before ipatool can publish an installable IPA. Failure
	// must prevent downloading, rather than leave a store package as an import.
	if !existingValidIPA(dest) {
		if err := downloads.WriteSidecar(dest, downloads.Sidecar{AppID: appID, VersionID: versionID, Email: lease.Email()}); err != nil {
			return nil, err
		}
	}
	jobID := "dl-" + strconv.FormatInt(time.Now().UnixMilli(), 10)
	ctx, cancel := context.WithCancel(parent)
	job := &downloadJob{id: jobID, cancel: cancel, dest: dest, expect: strings.TrimSpace(expectVersion), accountEmail: lease.Email(), lease: lease, tmpPath: tmpIPAPath(dest), done: make(chan struct{})}
	c.mu.Lock()
	c.downloads[jobID] = job
	c.mu.Unlock()

	started = true
	go c.runDownload(ctx, job, appID, versionID, outDir)
	return &DownloadStart{JobID: jobID}, nil
}

// downloadArgs follows ipatool download --purchase: the file is requested
// first, and a free license is taken only when Apple says it is missing.
// An already owned or removed app does not get a second purchase.
func (c *Client) downloadArgs(appID int64, versionID, dest string) []string {
	args := c.storeArgs(false, "download", "-i", strconv.FormatInt(appID, 10), "-o", dest, "--purchase")
	if versionID != "" {
		args = append(args, "--version-id", versionID)
	}
	return args
}

// resolveDownloadDir picks an ASCII directory for ipatool -o.
// Empty or non-ASCII out_dir uses the process IPADir (already relocated
// when $HOME has runes >127). Install still LatinCopy's a Cyrillic filename.
func (c *Client) resolveDownloadDir(outDir string) string {
	fallback := c.Paths.IPADir
	if fallback == "" || env.HasNonASCII(fallback) {
		fallback = env.PlaceIPADir(c.Paths.StateDir)
		if fallback == "" || env.HasNonASCII(fallback) {
			fallback = env.Resolve("", "", "").IPADir
		}
	}
	if outDir == "" || env.HasNonASCII(outDir) {
		return fallback
	}
	return outDir
}

func (c *Client) runDownload(ctx context.Context, job *downloadJob, appID int64, versionID, outDir string) {
	defer job.cancel() // Stop progress polling when the worker has finished.
	defer func() {
		c.mu.Lock()
		if !job.interrupted {
			delete(c.downloads, job.id)
		}
		c.mu.Unlock()
		c.DownloadMu.Unlock()
		if job.lease != nil {
			job.lease.Release()
		}
		close(job.done)
	}()

	dest := destIPAPath(outDir, appID, versionID)
	tmp := tmpIPAPath(dest)
	c.mu.Lock()
	job.dest = dest
	job.tmpPath = tmp
	c.mu.Unlock()

	// Reuse a complete IPA of this version_id. Fail tmp is left on disk for Range.
	if existingValidIPA(dest) {
		if !c.acceptIPA(job, dest, appID, versionID) {
			return
		}
		c.finishDownload(job, dest, appID, versionID)
		return
	}

	args := c.downloadArgs(appID, versionID, dest)

	go c.pollProgress(ctx, job)

	sizeBefore := fileSize(tmp)
	res := c.runDownloadAttempts(ctx, job, args)
	if ctx.Err() != nil {
		return
	}
	if res.Code != 0 {
		mapped := downloadFailure(res)
		if stopsDownload(mapped.Code) {
			c.failDownload(job, appID, versionID, mapped)
			return
		}
		if keepPartial(mapped.Code) || fileSize(tmp) > sizeBefore {
			c.failDownload(job, appID, versionID, mapped)
			return
		}
		if c.Log != nil {
			c.Log.Info("качаем заново", "job", job.id)
		}
		_ = os.Remove(tmp)
		res = c.execDownload(ctx, job, args)
		if ctx.Err() != nil {
			return
		}
		if res.Code != 0 {
			c.failDownload(job, appID, versionID, downloadFailure(res))
			return
		}
	}

	c.mu.Lock()
	path := job.dest
	c.mu.Unlock()
	if !c.acceptIPA(job, path, appID, versionID) {
		return
	}
	c.finishDownload(job, path, appID, versionID)
}

func (c *Client) acceptIPA(job *downloadJob, path string, appID int64, versionID string) bool {
	err := ipa.ExpectedShort(path, job.expect)
	if err == nil {
		return true
	}
	_ = os.Remove(path)
	mapped, ok := err.(*rerr.E)
	if !ok {
		mapped = rerr.New(rerr.InvalidPath, "это не пакет приложения")
	}
	c.failDownload(job, appID, versionID, mapped)
	return false
}

func (c *Client) runDownloadAttempts(ctx context.Context, job *downloadJob, args []string) execx.Result {
	var res execx.Result
	for attempt := 0; attempt <= 2; attempt++ {
		if attempt > 0 {
			c.emit("download.stage", map[string]any{"job": job.id, "stage": "retry", "attempt": attempt})
			select {
			case <-ctx.Done():
			case <-time.After(time.Duration(2+attempt) * time.Second):
			}
			if ctx.Err() != nil {
				c.cleanupTmp(job)
				c.emit("download.cancelled", map[string]any{"job": job.id})
				return res
			}
		}
		res = c.execDownload(ctx, job, args)
		if ctx.Err() != nil {
			c.cleanupTmp(job)
			c.emit("download.cancelled", map[string]any{"job": job.id})
			return res
		}
		if res.Code == 0 {
			return res
		}
		mapped := downloadFailure(res)
		if !shouldRetryDownload(mapped.Code, res.Combined()) {
			return res
		}
	}
	return res
}

func (c *Client) execDownload(ctx context.Context, job *downloadJob, args []string) execx.Result {
	if job.lease != nil {
		if err := job.lease.Check(ctx); err != nil {
			return execx.Result{Code: -1, Err: err}
		}
	}
	return execx.Run(ctx, c.Bin, args, c.storeOpts(execx.Options{
		Setpgid: true,
		OnProcess: func(p *os.Process) {
			c.mu.Lock()
			job.cmd = p
			c.mu.Unlock()
		},
		OnStderr: func(line string) {
			if strings.Contains(line, "\r") {
				return
			}
			red := rerr.Redact(line)
			switch {
			case strings.Contains(line, "Requesting recovery info"):
				c.emit("download.stage", map[string]any{"job": job.id, "stage": "recovery"})
			case strings.Contains(line, "Preparing download authorization"):
				c.emit("download.stage", map[string]any{"job": job.id, "stage": "authorization"})
			case strings.Contains(line, "License not found, purchasing"):
				c.emit("download.stage", map[string]any{"job": job.id, "stage": "license", "message": red})
			case strings.Contains(line, "Purchase successful"):
				c.emit("download.stage", map[string]any{"job": job.id, "stage": "license", "message": red})
			case strings.Contains(line, "Requesting download info"):
				c.emit("download.stage", map[string]any{"job": job.id, "stage": "info", "message": red})
			case strings.Contains(line, "Downloading version id"):
				c.emit("download.stage", map[string]any{"job": job.id, "stage": "version", "message": red})
			case strings.HasPrefix(strings.TrimSpace(line), "Download size:"):
				n := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "Download size:"))
				c.emit("download.stage", map[string]any{"job": job.id, "stage": "size", "total": atoi64(n)})
			case strings.HasPrefix(strings.TrimSpace(line), "Downloading to "):
				c.mu.Lock()
				job.tmpPath = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "Downloading to "))
				c.mu.Unlock()
				c.emit("download.stage", map[string]any{"job": job.id, "stage": "file", "path": job.tmpPath})
			case strings.Contains(line, "Patching IPA"):
				c.emit("download.stage", map[string]any{"job": job.id, "stage": "patch", "message": red})
			case strings.HasPrefix(strings.TrimSpace(line), "Saved to "):
				c.mu.Lock()
				job.dest = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "Saved to "))
				c.mu.Unlock()
				c.emit("download.stage", map[string]any{"job": job.id, "stage": "saved", "path": job.dest})
			}
		},
	}))
}

func downloadFailure(res execx.Result) *rerr.E {
	if e, ok := res.Err.(*rerr.E); ok {
		return e
	}
	return rerr.MapApple(res.Combined(), rerr.AppleHint{})
}

func keepPartial(code string) bool {
	switch code {
	case rerr.AppNotOwned, rerr.OwnedButNotServed, rerr.Cancelled:
		return true
	default:
		return false
	}
}

func stopsDownload(code string) bool {
	switch code {
	case "ACCOUNT_MISMATCH_LIBRARY", rerr.NotLoggedIn, rerr.Cancelled, rerr.SessionExpired,
		rerr.BadCredentials, rerr.Needs2FA, rerr.AppNotOwned, rerr.OwnedButNotServed, rerr.AppUnavailable,
		"STORE_RECOVERY_UNAVAILABLE", "STORE_RECOVERY_FAILED", "STORE_TERMS_REQUIRED", "STORE_DEVICE_VERIFICATION_REQUIRED", "STORE_DELIVERY_MISMATCH":
		return true
	}
	return false
}

func fileSize(path string) int64 {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return 0
	}
	return st.Size()
}

func (c *Client) failDownload(job *downloadJob, appID int64, versionID string, mapped *rerr.E) {
	c.mu.Lock()
	job.interrupted = true
	c.mu.Unlock()
	// Leave .ipa.tmp in place so the next download.start can continue it.
	if c.Log != nil {
		c.Log.Error("download failed",
			"job", job.id,
			"app_id", appID,
			"version_id", versionID,
			"code", mapped.Code,
			"msg", mapped.Message,
			"raw", mapped.Raw,
		)
	}
	c.emit("download.failed", map[string]any{
		"job":   job.id,
		"error": mapped,
	})
}

func (c *Client) finishDownload(job *downloadJob, path string, appID int64, versionID string) {
	st, _ := os.Stat(path)
	size := int64(0)
	if st != nil {
		size = st.Size()
	}
	bundle, vid, ver := downloads.ParseIPAName(filepath.Base(path))
	info, err := ipa.Inspect(path)
	if err != nil {
		c.failDownload(job, appID, versionID, rerr.New(rerr.InvalidPath, "не удалось проверить скачанный пакет"))
		return
	}
	bundle, ver = info.BundleID, info.ShortVersion
	if vid == "" {
		vid = versionID
	}
	icon := ""
	if c.Paths.IconsDir != "" && appID != 0 {
		icon = downloads.ExtractIcon(path, filepath.Join(c.Paths.IconsDir, strconv.FormatInt(appID, 10)+".png"))
	}
	if err := downloads.WriteSidecar(path, downloads.Sidecar{
		AppID:     appID,
		VersionID: vid,
		BundleID:  bundle,
		Name:      info.DisplayName,
		Version:   ver,
		Email:     job.accountEmail,
	}); err != nil {
		c.failDownload(job, appID, versionID, rerr.New(rerr.InvalidPath, "не удалось сохранить владельца пакета"))
		return
	}
	c.emit("download.done", map[string]any{
		"job":        job.id,
		"path":       path,
		"size":       size,
		"app_id":     appID,
		"bundle_id":  bundle,
		"version_id": vid,
		"version":    ver,
		"icon_path":  icon,
	})
}

func existingValidIPA(path string) bool {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() || st.Size() == 0 {
		return false
	}
	_, err = ipa.Inspect(path)
	return err == nil
}

func shouldRetryDownload(code, combined string) bool {
	if stopsDownload(code) {
		return false
	}
	switch code {
	case rerr.AppNotOwned, rerr.OwnedButNotServed, rerr.Cancelled, rerr.IncompatibleOS:
		return false
	case rerr.TransientStoreError:
		return true
	}
	lower := strings.ToLower(combined)
	return strings.Contains(combined, "403") || strings.Contains(lower, "forbidden")
}

func (c *Client) pollProgress(ctx context.Context, job *downloadJob) {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	var last int64
	var lastAt time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c.mu.Lock()
			tmp := job.tmpPath
			c.mu.Unlock()
			if tmp == "" {
				continue
			}
			st, err := os.Stat(tmp)
			if err != nil {
				continue
			}
			n := st.Size()
			now := time.Now()
			speed := int64(0)
			if !lastAt.IsZero() && now.After(lastAt) {
				dt := now.Sub(lastAt).Seconds()
				if dt > 0 {
					speed = int64(float64(n-last) / dt)
				}
			}
			last, lastAt = n, now
			c.emit("download.progress", map[string]any{
				"job":        job.id,
				"downloaded": n,
				"speed":      speed,
			})
		}
	}
}

func (c *Client) DownloadPause(jobID string) error {
	c.mu.Lock()
	job := c.downloads[jobID]
	if job == nil {
		c.mu.Unlock()
		return rerr.New(rerr.Internal, "нет активной загрузки")
	}
	if job.cmd == nil {
		c.mu.Unlock()
		return rerr.New(rerr.Internal, "загрузка ещё не началась")
	}
	if job.paused {
		c.mu.Unlock()
		return nil
	}
	pid := job.cmd.Pid
	if err := pauseProcess(pid); err != nil {
		c.mu.Unlock()
		return rerr.New(rerr.Internal, "не удалось поставить загрузку на паузу").WithRaw(err.Error())
	}
	job.paused = true
	c.mu.Unlock()
	c.emit("download.paused", map[string]any{"job": jobID})
	return nil
}

func (c *Client) DownloadResume(jobID string) error {
	c.mu.Lock()
	job := c.downloads[jobID]
	if job == nil {
		c.mu.Unlock()
		return rerr.New(rerr.Internal, "нет активной загрузки")
	}
	if job.cmd == nil {
		c.mu.Unlock()
		return rerr.New(rerr.Internal, "загрузка ещё не началась")
	}
	if !job.paused {
		c.mu.Unlock()
		return nil
	}
	pid := job.cmd.Pid
	if err := resumeProcess(pid); err != nil {
		c.mu.Unlock()
		return rerr.New(rerr.Internal, "не удалось продолжить загрузку").WithRaw(err.Error())
	}
	job.paused = false
	c.mu.Unlock()
	c.emit("download.resumed", map[string]any{"job": jobID})
	return nil
}

func (c *Client) DownloadCancel(jobID string) error {
	c.mu.Lock()
	job := c.downloads[jobID]
	if job == nil {
		c.mu.Unlock()
		return rerr.New(rerr.Internal, "нет такой загрузки")
	}
	cmd := job.cmd
	paused := job.paused
	done := job.done
	c.mu.Unlock()

	if cmd != nil && paused {
		_ = resumeProcess(cmd.Pid)
		c.mu.Lock()
		job.paused = false
		c.mu.Unlock()
	}
	job.cancel()
	if cmd != nil {
		_ = termProcess(cmd.Pid)
		time.AfterFunc(3*time.Second, func() {
			_ = killProcess(cmd.Pid)
		})
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(4 * time.Second):
		}
	}
	c.cleanupTmp(job)
	return nil
}

func (c *Client) cleanupTmp(job *downloadJob) {
	c.mu.Lock()
	tmp := job.tmpPath
	c.mu.Unlock()
	if tmp != "" {
		_ = os.Remove(tmp)
	}
}

// destIPAPath is a file inside outDir. ipatool -o is always an ASCII file path:
// a directory named "ipa" becomes dest "ipa" and tmp "ipa.ipa.tmp", then patch hits EISDIR.
func destIPAPath(outDir string, appID int64, versionID string) string {
	name := strconv.FormatInt(appID, 10)
	if versionID != "" {
		name += "_" + sanitizeFilePart(versionID)
	}
	return filepath.Join(outDir, name+".ipa")
}

func tmpIPAPath(dest string) string {
	return strings.TrimSuffix(dest, filepath.Ext(dest)) + ".ipa.tmp"
}

func sanitizeFilePart(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '_'
		default:
			return r
		}
	}, s)
	return s
}
