package types

import "fmt"

// SRID is the spatial reference system of every geometry the importer writes:
// EPSG:27700, OSGB 1936 / British National Grid (eastings/northings in metres),
// which is what the OS VectorMap District shapefiles use.
//
// MySQL only uses a SPATIAL index when the column is NOT NULL and declares an
// SRID, and every value written to such a column must carry that same SRID, so
// all insert paths build their geometry expression with GeomFromWKBSQL.
const SRID = 27700

// GeomFromWKBSQL returns the SQL expression that turns wkb (a bind parameter
// such as ":ogc_geom" or a literal such as "X'0101...'") into a geometry tagged
// with SRID. ST_GeomFromWKB(wkb, srid) is supported by MySQL, PostGIS and
// SpatiaLite.
func GeomFromWKBSQL(wkb string) string {
	return fmt.Sprintf("ST_GeomFromWKB(%s, %d)", wkb, SRID)
}
