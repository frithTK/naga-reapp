package jobs

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const maxRecordBytes = 32 * 1024

type journal struct {
	root string
	lock *os.File
}

func privateDir(path string) error {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return ErrStorage
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return ErrStorage
	}
	if err := secureDirectory(path); err != nil {
		return ErrStorage
	}
	return nil
}
func openJournal(root string) (*journal, error) {
	if root == "" {
		return nil, ErrStorage
	}
	if err := privateDir(root); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(root, ".lock")
	if info, err := os.Lstat(lockPath); err == nil && !info.Mode().IsRegular() {
		return nil, ErrStorage
	}
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, ErrStorage
	}
	if err := lockJournal(lock); err != nil {
		lock.Close()
		return nil, ErrStorage
	}
	return &journal{root, lock}, nil
}
func (j *journal) close() {
	if j.lock != nil {
		j.lock.Close()
		j.lock = nil
	}
}
func (j *journal) save(r record) error {
	data, err := json.Marshal(r)
	if err != nil || len(data) > maxRecordBytes || !idPattern.MatchString(r.Request.JobID) {
		return ErrStorage
	}
	tmp, err := os.CreateTemp(j.root, ".pending-")
	if err != nil {
		return ErrStorage
	}
	path := tmp.Name()
	defer os.Remove(path)
	if err = tmp.Chmod(0o600); err == nil {
		_, err = tmp.Write(data)
	}
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return ErrStorage
	}
	if err = replaceFile(path, filepath.Join(j.root, r.Request.JobID+".json")); err != nil {
		return ErrStorage
	}
	if err = syncDirectory(j.root); err != nil {
		return ErrStorage
	}
	return nil
}
func (j *journal) load(limit int) ([]record, error) {
	entries, err := os.ReadDir(j.root)
	if err != nil {
		return nil, ErrStorage
	}
	var result []record
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		if len(result) >= limit || entry.Type()&os.ModeSymlink != 0 || entry.IsDir() {
			return nil, ErrStorage
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxRecordBytes {
			return nil, ErrStorage
		}
		file, err := os.Open(filepath.Join(j.root, entry.Name()))
		if err != nil {
			return nil, ErrStorage
		}
		data, err := io.ReadAll(io.LimitReader(file, maxRecordBytes+1))
		file.Close()
		var r record
		if err != nil || len(data) > maxRecordBytes || json.Unmarshal(data, &r) != nil || !validRecord(r) || entry.Name() != r.Request.JobID+".json" {
			return nil, ErrStorage
		}
		result = append(result, r)
	}
	return result, nil
}
func validRecord(r record) bool {
	if r.Status.Transport != r.Request.Transport {
		return false
	}
	_, fp, err := normalize(r.Request)
	if err != nil || fp != r.Fingerprint {
		return false
	}
	if r.Schema != 1 || !idPattern.MatchString(r.Request.JobID) || r.Status.JobID != r.Request.JobID || !digestPattern.MatchString(r.Fingerprint) || r.Status.Generation == "" || r.Status.Revision == 0 || r.Request.UDID == "" || !filepath.IsAbs(r.Request.IPA) || r.Status.Backend != "go-ios" || r.Status.Operation != "install" {
		return false
	}
	if r.Status.Effect != "none" && r.Status.Effect != "intent" && r.Status.Effect != "confirmed" {
		return false
	}
	if r.Snapshot && !digestPattern.MatchString(r.Status.SHA256) {
		return false
	}
	if r.Status.Effect != "none" && (!r.Snapshot || r.Bundle == "") {
		return false
	}
	if r.Status.Stage == Done && (r.Status.Effect != "confirmed" || r.Status.Result == nil || !r.Status.Result.OK) {
		return false
	}
	if r.Status.Stage == Cancelled && r.Status.Effect != "none" {
		return false
	}
	switch r.Status.Stage {
	case Created, Preparing, Checking, Connecting, Installing, Verifying, Done, Failed, Cancelled, Interrupted:
		return true
	}
	return false
}
