package types

//nolint:goconst
var FieldTypes = map[string]string{
	"ID":         "varchar(36) NOT NULL",
	"GRIDREF":    "smallint NOT NULL",
	"FEATCODE":   "double precision DEFAULT NULL",
	"CLASSIFICA": "varchar(255) DEFAULT NULL",
	"DISTNAME":   "varchar(255) DEFAULT NULL",
	"JUNCTNUM":   "varchar(10) DEFAULT NULL",
	"HTMLNAME":   "varchar(255) DEFAULT NULL",
	"FONTHEIGHT": "varchar(22) DEFAULT NULL",
	"ORIENTATIO": "varchar(10) DEFAULT NULL",
	"ROADNUMBER": "varchar(10) DEFAULT NULL",
	"DRAWLEVEL":  "varchar(10) DEFAULT NULL",
	"OVERRIDE":   "varchar(10) DEFAULT NULL",
	"HEIGHT":     "varchar(10) DEFAULT NULL",

	// Boundary-Line
	"NAME":       "varchar(100) DEFAULT NULL",
	"DESCRIPTIO": "varchar(50) DEFAULT NULL",
	"AREA_CODE":  "varchar(3) DEFAULT NULL",
	"CODE":       "varchar(10) DEFAULT NULL",

	// Open Rivers
	"NAME1":      "varchar(250) DEFAULT NULL",
	"FORM":       "varchar(50) DEFAULT NULL",
	"FICTITIOUS": "varchar(5) DEFAULT NULL",

	// OpenMap Local
	"SITETHEME":  "varchar(50) DEFAULT NULL",
	"BUILDGTHEM": "varchar(50) DEFAULT NULL",
	"TYPE":       "varchar(100) DEFAULT NULL",
	"RATEDVOLT":  "varchar(10) DEFAULT NULL",
	"CHARGEMETH": "varchar(30) DEFAULT NULL",

	// Zoomstack (TYPE, NAME, NAME1 and HEIGHT are shared)
	"NUMBER": "varchar(20) DEFAULT NULL",
	"LEVEL":  "smallint DEFAULT NULL",
}
