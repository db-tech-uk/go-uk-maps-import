package mysql

import (
	"strings"
	"testing"
)

func TestGetTableSQLSpatialIndex(t *testing.T) {
	sql, err := MySQL{}.GetTableSQL("road.sd", MySQLTableParams, []string{"ID", "GRIDREF", "FEATCODE"})
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"CREATE TABLE IF NOT EXISTS road.sd (",
		"`ogc_geom` geometry NOT NULL SRID 27700",
		"PRIMARY KEY (`ID`, `GRIDREF`)",
		"SPATIAL INDEX `ogc_geom_sidx` (`ogc_geom`)",
		"ENGINE=MyISAM",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("table SQL missing %q:\n%s", want, sql)
		}
	}
}
