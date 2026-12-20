package engine

import (
	"reflect"
	"testing"
)

func testDBConfig() DBConfig {
	host, port, user, pass, schema, timeout := "10.0.0.1", "3307", "osdata", "secret", "osdata", 10

	return DBConfig{
		Host:    &host,
		Port:    &port,
		User:    &user,
		Pass:    &pass,
		Schema:  &schema,
		Timeout: &timeout,
	}
}

// Before the fix DSN formatted the pointer fields, giving addresses like 0xc000...
func TestDBConfigDSN(t *testing.T) {
	expected := "osdata:secret@tcp(10.0.0.1:3307)/osdata?timeout=10s"

	if got := testDBConfig().DSN(); got != expected {
		t.Errorf("expected %q, got %q", expected, got)
	}
}

func TestDBConfigDSNNilFields(t *testing.T) {
	expected := ":@tcp(:)/?timeout=0s"

	if got := (DBConfig{}).DSN(); got != expected {
		t.Errorf("expected %q, got %q", expected, got)
	}
}

// Before the fix the -usefiles path ran mysql with -h0xc000... etc.
func TestMySQLArgs(t *testing.T) {
	expected := []string{
		"--connect-timeout", "10",
		"-h10.0.0.1",
		"-P3307",
		"-uosdata",
		"-psecret",
		"-Dosdata",
		"-e", "source road/sd.sql",
	}

	if got := mysqlArgs(testDBConfig(), "road/sd.sql"); !reflect.DeepEqual(got, expected) {
		t.Errorf("expected %q, got %q", expected, got)
	}
}
