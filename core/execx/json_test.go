package execx_test

import (
	"testing"

	"restore/core/execx"
)

func TestFirstJSONSkipsGoIOSLogs(t *testing.T) {
	s := `{"time":"t","level":"WARN","msg":"go-ios agent is not running"}
["00008120-000171243E44A01E"]
`
	got := execx.FirstJSON(s)
	if got != `["00008120-000171243E44A01E"]` {
		t.Fatalf("got %q", got)
	}
}
