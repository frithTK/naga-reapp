package apple

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

type MetaCache struct {
	dir string
	mu  sync.Mutex
}

func NewMetaCache(dir string) *MetaCache {
	return &MetaCache{dir: dir}
}

type metaFile struct {
	Versions map[string]VersionMeta `json:"versions"`
}

func (m *MetaCache) Get(appID int64, versionID string) (*VersionMeta, bool) {
	if m == nil || m.dir == "" || versionID == "" {
		return nil, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.readLocked(appID)
	if !ok {
		return nil, false
	}
	v, ok := f.Versions[versionID]
	if !ok {
		return nil, false
	}
	cp := v
	return &cp, true
}

func (m *MetaCache) Put(appID int64, versionID string, meta *VersionMeta) {
	if m == nil || m.dir == "" || versionID == "" || meta == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f, _ := m.readLocked(appID)
	if f.Versions == nil {
		f.Versions = map[string]VersionMeta{}
	}
	f.Versions[versionID] = *meta
	_ = os.MkdirAll(m.dir, 0o700)
	path := m.path(appID)
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

func (m *MetaCache) readLocked(appID int64) (metaFile, bool) {
	b, err := os.ReadFile(m.path(appID))
	if err != nil {
		return metaFile{Versions: map[string]VersionMeta{}}, false
	}
	var f metaFile
	if json.Unmarshal(b, &f) != nil {
		return metaFile{Versions: map[string]VersionMeta{}}, false
	}
	if f.Versions == nil {
		f.Versions = map[string]VersionMeta{}
	}
	return f, true
}

func (m *MetaCache) path(appID int64) string {
	return filepath.Join(m.dir, strconv.FormatInt(appID, 10)+".json")
}
