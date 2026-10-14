package jobs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"

	"restore/core/downloads"
	rerr "restore/core/errors"
	ipa "restore/core/package"
)

func (m *Manager) checkLibrary() error {
	info, err := os.Stat(m.opts.Library)
	if err != nil || !os.SameFile(info, m.libraryInfo) {
		return failure("IPA_CHANGED", "каталог библиотеки изменился")
	}
	return nil
}

func (m *Manager) openSource(path string) (*downloads.InstallSource, error) {
	if err := m.checkLibrary(); err != nil {
		return nil, err
	}
	root, err := filepath.Abs(m.opts.Library)
	if err != nil {
		return nil, failure(rerr.InvalidPath, "библиотека пакетов недоступна")
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) || rel == "." || !strings.EqualFold(filepath.Ext(rel), ".ipa") {
		return nil, failure(rerr.InvalidPath, "пакет находится вне библиотеки")
	}
	return downloads.OpenInstallSource(m.library, rel)
}
func (m *Manager) snapshotPath(id string) string {
	return filepath.Join(m.opts.Library, ".install-jobs", id, "package.ipa")
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

type installSnapshot struct {
	manager              *Manager
	file                 *os.File
	parent               *os.Root
	parentName           string
	parentInfo, fileInfo os.FileInfo
}

func (s *installSnapshot) close() { s.file.Close(); s.parent.Close() }
func (s *installSnapshot) verify(ctx context.Context, digest string) error {
	if err := s.manager.checkLibrary(); err != nil {
		return err
	}
	parent, err := s.manager.library.Stat(s.parentName)
	if err != nil || !os.SameFile(parent, s.parentInfo) {
		return failure("IPA_CHANGED", "каталог копии пакета изменился")
	}
	info, err := s.parent.Lstat("package.ipa")
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(info, s.fileInfo) {
		return failure("IPA_CHANGED", "копия пакета изменилась")
	}
	return verifyFileDigest(ctx, s.file, digest)
}

func (m *Manager) snapshot(ctx context.Context, req Request, source *downloads.InstallSource) (*installSnapshot, string, string, string, error) {
	if err := m.checkLibrary(); err != nil {
		return nil, "", "", "", err
	}
	if err := source.Verify(); err != nil {
		return nil, "", "", "", err
	}
	if err := m.library.Mkdir(".install-jobs", 0o700); err != nil && !os.IsExist(err) {
		return nil, "", "", "", ErrStorage
	}
	stagingInfo, err := m.library.Lstat(".install-jobs")
	if err != nil || !stagingInfo.IsDir() || stagingInfo.Mode()&os.ModeSymlink != 0 {
		return nil, "", "", "", ErrStorage
	}
	staging, err := m.library.OpenRoot(".install-jobs")
	if err != nil {
		return nil, "", "", "", ErrStorage
	}
	defer staging.Close()
	opened, err := staging.Stat(".")
	if err != nil || !os.SameFile(stagingInfo, opened) {
		return nil, "", "", "", ErrStorage
	}
	if err := secureRootDirectory(staging); err != nil {
		return nil, "", "", "", ErrStorage
	}
	if err := staging.Mkdir(req.JobID, 0o700); err != nil {
		return nil, "", "", "", ErrStorage
	}
	parent, err := staging.OpenRoot(req.JobID)
	if err != nil {
		return nil, "", "", "", ErrStorage
	}
	s := &installSnapshot{manager: m, parent: parent, parentName: filepath.Join(".install-jobs", req.JobID)}
	ok := false
	defer func() {
		if !ok {
			if s.file != nil {
				s.file.Close()
			}
			parent.Close()
		}
	}()
	s.parentInfo, err = parent.Stat(".")
	if err != nil {
		return nil, "", "", "", ErrStorage
	}
	if err := secureRootDirectory(parent); err != nil {
		return nil, "", "", "", ErrStorage
	}
	file, err := parent.OpenFile("package.ipa", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, "", "", "", ErrStorage
	}
	hash := sha256.New()
	size, copyErr := io.CopyBuffer(io.MultiWriter(file, hash), contextReader{ctx, io.NewSectionReader(source.File, 0, source.Info.Size())}, make([]byte, 128*1024))
	if copyErr == nil {
		copyErr = file.Sync()
	}
	closeErr := file.Close()
	if copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		if ctx.Err() != nil {
			return nil, "", "", "", ctx.Err()
		}
		return nil, "", "", "", failure(rerr.DiskFull, "не удалось подготовить копию пакета")
	}
	if err := source.Verify(); err != nil {
		return nil, "", "", "", err
	}
	if size != source.Info.Size() {
		return nil, "", "", "", failure("IPA_CHANGED", "пакет изменился")
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	if req.SHA256 != "" && req.SHA256 != digest {
		return nil, "", "", "", failure("IPA_CHANGED", "digest пакета не совпадает")
	}
	// Detect in-place changes even if the source's size and timestamp were restored.
	if err := verifyFileDigest(ctx, source.File, digest); err != nil {
		return nil, "", "", "", err
	}
	s.file, err = downloads.OpenInstallFile(parent, "package.ipa")
	if err != nil {
		return nil, "", "", "", ErrStorage
	}
	s.fileInfo, err = s.file.Stat()
	if err != nil || !s.fileInfo.Mode().IsRegular() {
		return nil, "", "", "", ErrStorage
	}
	if err := s.verify(ctx, digest); err != nil {
		return nil, "", "", "", err
	}
	info, err := ipa.InspectFile(s.file)
	if err != nil {
		return nil, "", "", "", err
	}
	if info.BundleID == "" || (req.Bundle != "" && req.Bundle != info.BundleID) {
		return nil, "", "", "", failure(rerr.InvalidPath, "bundle ID не совпадает с выбранным пакетом")
	}
	if err := syncRootDirectory(parent); err != nil {
		return nil, "", "", "", ErrStorage
	}
	ok = true
	return s, digest, info.BundleID, info.ShortVersion, nil
}
func verifyDigest(ctx context.Context, path, digest string) error {
	file, err := os.Open(path)
	if err != nil {
		return failure("IPA_CHANGED", "копия пакета недоступна")
	}
	defer file.Close()
	return verifyFileDigest(ctx, file, digest)
}

func verifyFileDigest(ctx context.Context, file *os.File, digest string) error {
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return failure("IPA_CHANGED", "копия пакета недоступна")
	}
	hash := sha256.New()
	if _, err := io.CopyBuffer(hash, contextReader{ctx, io.NewSectionReader(file, 0, info.Size())}, make([]byte, 128*1024)); err != nil {
		return err
	}
	if !digestPattern.MatchString(digest) || hex.EncodeToString(hash.Sum(nil)) != digest {
		return failure("IPA_CHANGED", "копия пакета изменилась")
	}
	return nil
}
func (m *Manager) cleanupSnapshot(id string) {
	path := m.snapshotPath(id)
	rel, err := filepath.Rel(m.opts.Library, path)
	if err == nil {
		_ = m.library.Remove(rel)
		_ = m.library.Remove(filepath.Dir(rel))
	}
}
