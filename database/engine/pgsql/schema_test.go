package pgsql

import (
	"strings"
	"testing"
)

func TestGetTableSQLSpatialIndex(t *testing.T) {
	sql, err := PgSQL{}.GetTableSQL("road.sd", PgSQLTableParams, []string{"ID", "GRIDREF", "FEATCODE"})
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"CREATE TABLE IF NOT EXISTS road.sd (",
		"ogc_geom geometry(Geometry, 27700) NOT NULL",
		"UNIQUE (ID, GRIDREF)",
		"CREATE INDEX IF NOT EXISTS road_sd_ogc_geom_gist ON road.sd USING GIST (ogc_geom);",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("table SQL missing %q:\n%s", want, sql)
		}
	}
}
