package apple

import (
	"testing"

	rerr "restore/core/errors"
)

func TestPickCompatLatestOK(t *testing.T) {
	vers := []Version{
		{ExternalVersionID: "1"},
		{ExternalVersionID: "2", IsLatest: true},
	}
	mins := map[string]string{"1": "12.0", "2": "15.0"}
	got, err := pickCompat(vers, mapMeta(mins), "27.0", "")
	if err != nil {
		t.Fatal(err)
	}
	if got.VersionID != "2" || got.Steps != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestPickCompatMiddle(t *testing.T) {
	vers := []Version{
		{ExternalVersionID: "10"},
		{ExternalVersionID: "20"},
		{ExternalVersionID: "30"},
		{ExternalVersionID: "40", IsLatest: true},
	}
	mins := map[string]string{"10": "12.0", "20": "15.0", "30": "18.0", "40": "26.0"}
	got, err := pickCompat(vers, mapMeta(mins), "17.0", "")
	if err != nil {
		t.Fatal(err)
	}
	if got.VersionID != "20" {
		t.Fatalf("%+v", got)
	}
}

func TestPickCompatBefore(t *testing.T) {
	vers := []Version{
		{ExternalVersionID: "10"},
		{ExternalVersionID: "20"},
		{ExternalVersionID: "30", IsLatest: true},
	}
	mins := map[string]string{"10": "12.0", "20": "15.0", "30": "15.0"}
	got, err := pickCompat(vers, mapMeta(mins), "27.0", "30")
	if err != nil {
		t.Fatal(err)
	}
	if got.VersionID != "20" {
		t.Fatalf("tryOlder must not return the same latest: %+v", got)
	}
}

func TestPickCompatAllTooNew(t *testing.T) {
	vers := []Version{
		{ExternalVersionID: "1"},
		{ExternalVersionID: "2", IsLatest: true},
	}
	mins := map[string]string{"1": "26.0", "2": "27.0"}
	_, err := pickCompat(vers, mapMeta(mins), "17.0", "")
	if err == nil {
		t.Fatal("expected INCOMPATIBLE_OS")
	}
	if e, ok := err.(*rerr.E); !ok || e.Code != rerr.IncompatibleOS {
		t.Fatalf("%v", err)
	}
}

func TestPickCompatAllEmptyMinOS(t *testing.T) {
	vers := []Version{
		{ExternalVersionID: "1"},
		{ExternalVersionID: "2", IsLatest: true},
	}
	_, err := pickCompat(vers, mapMeta(map[string]string{"1": "", "2": ""}), "17.0", "")
	if err == nil {
		t.Fatal("expected INCOMPATIBLE_OS")
	}
	if e, ok := err.(*rerr.E); !ok || e.Code != rerr.IncompatibleOS {
		t.Fatalf("%v", err)
	}
}

func TestPickCompatEmptyLatestUsesMiddle(t *testing.T) {
	vers := []Version{
		{ExternalVersionID: "10"},
		{ExternalVersionID: "20"},
		{ExternalVersionID: "30", IsLatest: true},
	}
	mins := map[string]string{"10": "12.0", "20": "15.0", "30": ""}
	got, err := pickCompat(vers, mapMeta(mins), "17.0", "")
	if err != nil {
		t.Fatal(err)
	}
	if got.VersionID != "20" {
		t.Fatalf("%+v", got)
	}
}

func TestPickCompatSortsNumeric(t *testing.T) {
	vers := []Version{
		{ExternalVersionID: "30", IsLatest: true},
		{ExternalVersionID: "10"},
		{ExternalVersionID: "20"},
	}
	mins := map[string]string{"10": "12.0", "20": "15.0", "30": "26.0"}
	got, err := pickCompat(vers, mapMeta(mins), "17.0", "")
	if err != nil {
		t.Fatal(err)
	}
	if got.VersionID != "20" {
		t.Fatalf("%+v", got)
	}
}

func mapMeta(mins map[string]string) versionMetaFn {
	return func(id string) (string, string, error) {
		return mins[id], "1.0", nil
	}
}
