package types

import "testing"

func TestGeomFromWKBSQL(t *testing.T) {
	tests := map[string]string{
		":ogc_geom":     "ST_GeomFromWKB(:ogc_geom, 27700)",
		"X'0101000000'": "ST_GeomFromWKB(X'0101000000', 27700)",
	}

	for in, want := range tests {
		if got := GeomFromWKBSQL(in); got != want {
			t.Errorf("GeomFromWKBSQL(%q) = %q, want %q", in, got, want)
		}
	}
}
