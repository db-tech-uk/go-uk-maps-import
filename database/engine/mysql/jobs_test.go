package mysql

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"

	"go-uk-maps-import/database/types"
)

//nolint:ireturn // sqlmock.New only hands back the Sqlmock interface
func newMockMySQL(t *testing.T) (MySQL, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	return MySQL{DB: sqlx.NewDb(db, "mysql")}, mock
}

// Before the fix a failing CREATE TABLE went through MustExec and panicked.
func TestCreateTablesJobReturnsExecError(t *testing.T) {
	e, mock := newMockMySQL(t)
	mock.ExpectExec("CREATE TABLE IF NOT EXISTS").WillReturnError(errors.New("disk full"))

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("CreateTablesJob panicked: %v", r)
		}
	}()

	j := &CreateTablesJob{}
	job, err := j.Setup("test", struct{}{})
	if err != nil {
		t.Fatal(err)
	}

	_, err = j.Run(job, e)
	if err == nil {
		t.Fatal("expected an error, got nil")
	}

	if !strings.Contains(err.Error(), "disk full") || !strings.Contains(err.Error(), "creating table") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestCreateTablesJobCreatesEveryTable(t *testing.T) {
	e, mock := newMockMySQL(t)

	j := &CreateTablesJob{}
	job, err := j.Setup("test", struct{}{})
	if err != nil {
		t.Fatal(err)
	}

	for range job.Tasks {
		mock.ExpectExec("CREATE TABLE IF NOT EXISTS").WillReturnResult(sqlmock.NewResult(0, 0))
	}

	if _, err := j.Run(job, e); err != nil {
		t.Fatal(err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// Before the fix a failing CREATE/DROP DATABASE went through MustExec and panicked.
func TestBulkActionReturnsExecErrors(t *testing.T) {
	e, mock := newMockMySQL(t)
	mock.MatchExpectationsInOrder(false)

	// listed first so it claims the road statement; every other layer succeeds
	mock.ExpectExec(regexp.QuoteMeta("CREATE DATABASE IF NOT EXISTS `road`")).WillReturnError(errors.New("access denied"))
	for i := 1; i < len(types.MapLayers); i++ {
		mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").WillReturnResult(sqlmock.NewResult(0, 0))
	}

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("bulkAction panicked: %v", r)
		}
	}()

	j := &CreateDatabasesJob{}
	job, err := j.Setup("test", struct{}{})
	if err != nil {
		t.Fatal(err)
	}

	_, err = j.Run(job, e)
	if err == nil {
		t.Fatal("expected an error, got nil")
	}

	if !strings.Contains(err.Error(), "`road`") || !strings.Contains(err.Error(), "access denied") {
		t.Errorf("error should name the failing statement, got: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestBulkActionSucceeds(t *testing.T) {
	e, mock := newMockMySQL(t)
	mock.MatchExpectationsInOrder(false)

	for range types.MapLayers {
		mock.ExpectExec("DROP DATABASE IF EXISTS").WillReturnResult(sqlmock.NewResult(0, 0))
	}

	j := &ClearDownJob{}
	job, err := j.Setup("test", struct{}{})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := j.Run(job, e); err != nil {
		t.Fatal(err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
