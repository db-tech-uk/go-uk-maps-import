// Package geopackage reads the feature tables of a GeoPackage
// (https://www.geopackage.org): a SQLite database whose geometries are WKB
// with a short header of their own. It needs no spatial extension: the
// header is read here and the WKB handed on as it is.
package geopackage

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"

	_ "github.com/mattn/go-sqlite3" // the sqlite3 driver
)

// BritishNationalGrid is the coordinate system the map data is held in:
// EPSG:27700, OSGB 1936 / British National Grid.
const BritishNationalGrid = 27700

var (
	// ErrNotGeoPackage is wrapped by the error for a geometry or file that is
	// not a GeoPackage's.
	ErrNotGeoPackage = errors.New("not a GeoPackage")

	// ErrCoordinateSystem is wrapped by the error for a table not in British
	// National Grid.
	ErrCoordinateSystem = errors.New("coordinate system is not British National Grid")
)

// File is an open GeoPackage, read only.
type File struct {
	db *sql.DB
}

// Open opens a GeoPackage for reading.
func Open(path string) (*File, error) {
	db, err := sql.Open("sqlite3", "file:"+url.PathEscape(path)+"?mode=ro&immutable=1")
	if err != nil {
		return nil, err
	}

	if err := db.PingContext(context.Background()); err != nil {
		db.Close()

		return nil, fmt.Errorf("%w: %v: %w", ErrNotGeoPackage, path, err)
	}

	return &File{db: db}, nil
}

// Close closes the file.
func (f *File) Close() error {
	return f.db.Close()
}

// Tables lists the feature tables, in name order.
func (f *File) Tables() ([]string, error) {
	rows, err := f.db.QueryContext(context.Background(), "SELECT table_name FROM gpkg_contents WHERE data_type = 'features' ORDER BY table_name")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotGeoPackage, err)
	}
	defer rows.Close()

	var tables []string

	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}

		tables = append(tables, t)
	}

	return tables, rows.Err()
}

// Table is a feature table: its geometry column and its other columns.
type Table struct {
	f        *File
	Name     string
	Geometry string
	SRS      int
	Columns  []string
}

// Table describes a feature table. Its geometries must be in British
// National Grid.
func (f *File) Table(name string) (Table, error) {
	t := Table{f: f, Name: name}

	err := f.db.QueryRowContext(context.Background(), "SELECT column_name, srs_id FROM gpkg_geometry_columns WHERE table_name = ?", name).Scan(&t.Geometry, &t.SRS)
	if err != nil {
		return Table{}, fmt.Errorf("table %s: %w", name, err)
	}

	if t.SRS != BritishNationalGrid {
		return Table{}, fmt.Errorf("table %s: %w (SRS %d)", name, ErrCoordinateSystem, t.SRS)
	}

	rows, err := f.db.QueryContext(context.Background(), "SELECT name FROM pragma_table_info(?) ORDER BY cid", name)
	if err != nil {
		return Table{}, err
	}
	defer rows.Close()

	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return Table{}, err
		}

		if c != t.Geometry {
			t.Columns = append(t.Columns, c)
		}
	}

	return t, rows.Err()
}

// Count is the table's number of features, those matching where if it is
// not empty (an SQL condition, such as "type = 'National'").
func (t Table) Count(where string) (int, error) {
	var n int

	err := t.f.db.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM "+quote(t.Name)+condition(where)).Scan(&n)

	return n, err
}

// Each calls fn with every feature's attributes, by column, and its
// geometry as WKB, in the table's order; only those matching where if it is
// not empty. Features with empty geometries are skipped. Text columns are
// strings, and NULLs nil.
func (t Table) Each(where string, fn func(attrs map[string]any, wkb []byte) error) error {
	cols := make([]string, 0, len(t.Columns)+1)
	for _, c := range t.Columns {
		cols = append(cols, quote(c))
	}

	cols = append(cols, quote(t.Geometry))

	//nolint:gosec // column and table names are quoted; conditions are written in the code, not taken from input
	rows, err := t.f.db.QueryContext(context.Background(), "SELECT "+strings.Join(cols, ", ")+" FROM "+quote(t.Name)+condition(where))
	if err != nil {
		return fmt.Errorf("table %s: %w", t.Name, err)
	}
	defer rows.Close()

	values := make([]any, len(cols))
	ptrs := make([]any, len(cols))

	for i := range values {
		ptrs[i] = &values[i]
	}

	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}

		blob, _ := values[len(values)-1].([]byte)

		wkb, empty, err := DecodeGeometry(blob)
		if err != nil {
			return fmt.Errorf("table %s: %w", t.Name, err)
		}

		if empty {
			continue
		}

		attrs := make(map[string]any, len(t.Columns))

		for i, c := range t.Columns {
			if b, ok := values[i].([]byte); ok {
				attrs[c] = string(b)
			} else {
				attrs[c] = values[i]
			}
		}

		if err := fn(attrs, wkb); err != nil {
			return err
		}
	}

	return rows.Err()
}

// DecodeGeometry splits a GeoPackage geometry into its WKB, after the
// header: magic "GP", version, flags, SRS id and an optional envelope.
// empty reports a geometry the header marks as empty.
func DecodeGeometry(blob []byte) ([]byte, bool, error) {
	if len(blob) < 8 || blob[0] != 'G' || blob[1] != 'P' {
		return nil, false, fmt.Errorf("%w: geometry header", ErrNotGeoPackage)
	}

	flags := blob[3]
	empty := flags&0x10 != 0

	var envelope int

	switch (flags >> 1) & 0x07 {
	case 0:
	case 1:
		envelope = 32
	case 2, 3:
		envelope = 48
	case 4:
		envelope = 64
	default:
		return nil, false, fmt.Errorf("%w: envelope type %d", ErrNotGeoPackage, (flags>>1)&0x07)
	}

	start := 8 + envelope
	if len(blob) < start {
		return nil, false, fmt.Errorf("%w: geometry too short", ErrNotGeoPackage)
	}

	return blob[start:], empty, nil
}

// SRS is the SRS id a geometry's header names.
func SRS(blob []byte) (int32, error) {
	if len(blob) < 8 || blob[0] != 'G' || blob[1] != 'P' {
		return 0, fmt.Errorf("%w: geometry header", ErrNotGeoPackage)
	}

	var order binary.ByteOrder = binary.BigEndian
	if blob[3]&0x01 != 0 {
		order = binary.LittleEndian
	}

	return int32(order.Uint32(blob[4:8])), nil //nolint:gosec // an SRS id is 32 bits by definition
}

func quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func condition(where string) string {
	if strings.TrimSpace(where) == "" {
		return ""
	}

	return " WHERE " + where
}
