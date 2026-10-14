package downloads

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"

	rerr "restore/core/errors"
)

// InstallSource binds the IPA and its ownership metadata to the same opened
// directory before acknowledging a job. os.Root confines every open even if
// a directory or symlink is replaced concurrently.
type InstallSource struct {
	File             *os.File
	Info             os.FileInfo
	Sidecar          Sidecar
	library          *os.Root
	parent           *os.Root
	parentName, name string
	parentInfo       os.FileInfo
	metadataInfo     os.FileInfo
	metadata         []byte
}

func OpenInstallSource(library *os.Root, relative string) (*InstallSource, error) {
	if !filepath.IsLocal(relative) || !strings.EqualFold(filepath.Ext(relative), ".ipa") || strings.Split(relative, string(os.PathSeparator))[0] == ".install-jobs" {
		return nil, invalidSource()
	}
	parentName, name := filepath.Dir(relative), filepath.Base(relative)
	parent, err := library.OpenRoot(parentName)
	if err != nil {
		return nil, invalidSource()
	}
	s := &InstallSource{library: library, parent: parent, parentName: parentName, name: name}
	ok := false
	defer func() {
		if !ok {
			s.Close()
		}
	}()
	s.parentInfo, err = parent.Stat(".")
	if err != nil {
		return nil, invalidSource()
	}
	info, err := parent.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, invalidSource()
	}
	s.File, err = OpenInstallFile(parent, name)
	if err != nil {
		return nil, invalidSource()
	}
	s.Info, err = s.File.Stat()
	if err != nil || !s.Info.Mode().IsRegular() || !os.SameFile(info, s.Info) {
		return nil, changedSource()
	}
	s.Sidecar, s.metadataInfo, s.metadata, err = readInstallMetadata(parent, name+".json")
	if err != nil {
		return nil, err
	}
	if err = s.Verify(); err != nil {
		return nil, err
	}
	ok = true
	return s, nil
}

func (s *InstallSource) Close() {
	if s.File != nil {
		s.File.Close()
	}
	if s.parent != nil {
		s.parent.Close()
	}
}

// Verify is used until the private snapshot is complete. Afterwards the
// captured owner and snapshot, rather than mutable library paths, are used.
func (s *InstallSource) Verify() error {
	parent, err := s.library.Stat(s.parentName)
	if err != nil || !os.SameFile(parent, s.parentInfo) {
		return changedSource()
	}
	info, err := s.parent.Lstat(s.name)
	if err != nil || !info.Mode().IsRegular() || !sameSourceState(info, s.Info) {
		return changedSource()
	}
	_, metadataInfo, data, err := readInstallMetadata(s.parent, s.name+".json")
	if err != nil {
		return changedSource()
	}
	if (metadataInfo == nil) != (s.metadataInfo == nil) || !bytes.Equal(data, s.metadata) {
		return changedSource()
	}
	if metadataInfo != nil && !os.SameFile(metadataInfo, s.metadataInfo) {
		return changedSource()
	}
	return nil
}

func readInstallMetadata(parent *os.Root, name string) (Sidecar, os.FileInfo, []byte, error) {
	info, err := parent.Lstat(name)
	if os.IsNotExist(err) {
		return Sidecar{}, nil, nil, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64*1024 {
		return Sidecar{}, nil, nil, invalidSource()
	}
	file, err := OpenInstallFile(parent, name)
	if err != nil {
		return Sidecar{}, nil, nil, invalidSource()
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return Sidecar{}, nil, nil, changedSource()
	}
	data, err := io.ReadAll(io.LimitReader(file, 64*1024+1))
	final, statErr := file.Stat()
	linked, linkErr := parent.Lstat(name)
	if err != nil || statErr != nil || linkErr != nil || !linked.Mode().IsRegular() || !os.SameFile(info, linked) || final.Size() != info.Size() || !final.ModTime().Equal(info.ModTime()) || len(data) > 64*1024 {
		return Sidecar{}, nil, nil, changedSource()
	}
	sidecar, err := decodeInstallMetadata(data)
	return sidecar, info, data, err
}

func invalidSource() error {
	return rerr.New(rerr.InvalidPath, "не удалось проверить пакет и сведения о владельце")
}
func changedSource() error {
	return rerr.New("IPA_CHANGED", "пакет или сведения о владельце изменились")
}
