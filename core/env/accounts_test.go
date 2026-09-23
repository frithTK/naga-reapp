package env_test

import (
	"os"
	"path/filepath"
	"testing"

	"restore/core/env"
)

func TestLoadAccountsLiteral(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "accounts.env")
	body := "RESTORE_A_EMAIL=a@b.c\nRESTORE_A_PASSWORD=(Ytrewq24!\nRESTORE_C_EMAIL=c@d.e\n# comment\nRESTORE_KEYCHAIN_PASSPHRASE=k\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := env.LoadAccounts(p)
	if err != nil {
		t.Fatal(err)
	}
	if a.Slots["A"].Password != "(Ytrewq24!" {
		t.Fatalf("password parsed wrong: %q", a.Slots["A"].Password)
	}
	pub := a.PublicSlots()
	for _, s := range pub {
		if _, ok := s["password"]; ok {
			t.Fatal("password leaked in public slots")
		}
	}
	if a.KeychainPassphrase != "k" {
		t.Fatalf("keychain %s", a.KeychainPassphrase)
	}
}
