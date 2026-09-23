package env

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

type Slot struct {
	Name  string
	Email string
	// Password is kept in-process only and never serialized to the client.
	Password string
}

type Accounts struct {
	Slots               map[string]Slot
	KeychainPassphrase  string
	Country             string
	Path                string
}

func DefaultAccountsPath() string {
	home, _ := os.UserHomeDir()
	naga := filepath.Join(home, ".config", "naga-restore", "accounts.env")
	if _, err := os.Stat(naga); err == nil {
		return naga
	}
	legacy := filepath.Join(home, ".config", "restore", "accounts.env")
	if _, err := os.Stat(legacy); err == nil {
		return legacy
	}
	return naga
}

// LoadAccounts reads KEY=VALUE literally, the same way scripts/lib-accounts.sh
// does: no shell expansion, so parentheses in Apple passwords stay intact.
func LoadAccounts(path string) (*Accounts, error) {
	if path == "" {
		path = DefaultAccountsPath()
	}
	a := &Accounts{
		Slots:              map[string]Slot{},
		KeychainPassphrase: "restore-local-keychain",
		Country:            "",
		Path:               path,
	}
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return a, nil
		}
		return nil, err
	}
	defer f.Close()

	vals := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimSuffix(sc.Text(), "\r"))
		if line == "" || strings.HasPrefix(line, "#") || !strings.Contains(line, "=") {
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		key = strings.TrimSpace(strings.TrimPrefix(key, "export "))
		if !strings.HasPrefix(key, "RESTORE_") {
			continue
		}
		value = unquote(value)
		vals[key] = value
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}

	if v := vals["RESTORE_KEYCHAIN_PASSPHRASE"]; v != "" {
		a.KeychainPassphrase = v
	}
	if v := os.Getenv("RESTORE_KEYCHAIN_PASSPHRASE"); v != "" {
		a.KeychainPassphrase = v
	}
	a.Country = vals["RESTORE_COUNTRY"]

	for _, name := range []string{"A", "B", "C"} {
		email := vals["RESTORE_"+name+"_EMAIL"]
		if email == "" {
			continue
		}
		a.Slots[name] = Slot{
			Name:     name,
			Email:    email,
			Password: vals["RESTORE_"+name+"_PASSWORD"],
		}
	}
	return a, nil
}

func unquote(v string) string {
	if len(v) >= 2 {
		if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
			return v[1 : len(v)-1]
		}
	}
	return v
}

func (a *Accounts) PublicSlots() []map[string]string {
	out := make([]map[string]string, 0, len(a.Slots))
	for _, name := range []string{"A", "B", "C"} {
		s, ok := a.Slots[name]
		if !ok {
			continue
		}
		out = append(out, map[string]string{"name": s.Name, "email": s.Email})
	}
	return out
}
