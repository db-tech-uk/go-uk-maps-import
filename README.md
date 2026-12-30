# Go UK Maps Importer

Imports Ordnance Survey OpenData from the Ordnance Survey Data Hub's downloads
API, for the [go-uk-maps](https://github.com/db-tech-uk/go-uk-maps) tile
server:

```
https://api.os.uk/downloads/v1/products
```

### Usage

```
go build go-uk-maps-import.go
./go-uk-maps-import -h
```

### Examples

```
./go-uk-maps-import -v -dbengine mysql -dbport 3308 -download
./go-uk-maps-import -v -dbengine mysql -dbport 3308 -countsonly
./go-uk-maps-import -v -dbengine mysql -dbport 3308 -download -products boundaryline,openrivers
./go-uk-maps-import -v -dbengine mysql -dbport 3308 -countsonly -products district,boundaryline,openrivers
./go-uk-maps-import -v -dbengine mysql -dbport 3308 -download -products openmaplocal
./go-uk-maps-import -v -dbengine mysql -dbport 3308 -download -products zoomstack
./go-uk-maps-import -v -dbengine mysql -dbport 3308 -download -products opengreenspace,builtupareas
./go-uk-maps-import -v -dbengine mysql -dbport 3308 -download -products opennames
```

### Products

`-products` names the products to work on, comma-separated; without it, the
importer works on District alone, as it always has.

| Product | OS product | Stored as |
|---|---|---|
| `district` | VectorMap District, a download per 100 km square | a database per layer (`road`, `woodland`…), as before |
| `boundaryline` | Boundary-Line, GB | `boundaryline_<layer>`: outlines clipped to 10 km squares; `boundaryline_<layer>_polygon`: whole areas |
| `openrivers` | Open Rivers, GB | `openrivers_watercourse_link` |
| `openmaplocal` | OpenMap Local, a download per 100 km square | `openmaplocal_<layer>`: District's layers (less administrative boundaries, ornaments and spot heights) plus `important_building` and `car_charging_point`, stored as District's are |
| `zoomstack` | Open Zoomstack, one GeoPackage for GB | `zoomstack_<table>[_part]`: its 21 tables, read from the GeoPackage, split by the zooms OS's Road style draws their classes at (see below) |
| `opengreenspace` | Open Greenspace, one GeoPackage for GB | `opengreenspace_site`: sites' outlines clipped to 10 km squares, and `opengreenspace_site_polygon`: sites clipped to 10 km squares as filled pieces, each with its function (as `SITE_FUNCTION`, since MySQL will not take `FUNCTION` as a column name) and first name; `opengreenspace_access_point`: entrances, with their access type and site |
| `builtupareas` | Open Built Up Areas, one GeoPackage for GB | `builtupareas_built_up_area` and `builtupareas_built_up_area_polygon`: the official built-up areas' outlines and filled pieces, as Greenspace's sites, with name and area in hectares; `builtupareas_built_up_area_low[_polygon]`: the same in 100 km squares, simplified to 20 m, for zooms 8 to 10 |
| `opennames` | Open Names, one GeoPackage for GB | a search index of places, roads and stations, each a single table (`gb`) rather than one per square: `opennames_name` (a row per feature: names, normal form, local type, rank class, place, district, county, box, its point as geometry) and `opennames_word` (a row per word each is found by, indexed for prefix lookups) |

OpenMap Local is about 19 GB for Great Britain, as measured by a test import
of two squares. Each of its layers is imported from that layer's file in
every square's download. A feature crossing a square's edge is in both
squares' files, whole and with the same id, so it is stored once.

An unknown product stops the importer before it changes anything.

- **Kept apart.** Each product's layers have names of their own, starting
  with the product's id (District's keep their names). `-cleardown`, table
  creation and `-countsonly` cover only the products named, so importing one
  product never changes another's data.
- **Downloads.** With `-download`, each product's GB download (or District's
  downloads per square) is fetched into
  `resources/mapdata-source-files/zip/<product>`, its MD5 checked against the
  one OS publishes, and unpacked: vector products into
  `resources/mapdata-source-files/<product>`, keeping their folders. A
  download already there with the right MD5 is not fetched again.
- **Boundary-Line** has 18 layers. Each area layer is stored twice: its
  outlines, clipped to the 10 km squares they cross (a row per piece, with
  an id of its own), which the tile server draws; and its whole areas, once
  per 100 km square they touch. Storing large areas whole in every 10 km
  square, as District's layers are, would take about 180 GB. High water is
  stored as lines alone.
- **Row counts.** `-countsonly` reports rows per product, and needs no data
  folder.
- **Open Names** keeps cities, towns, villages, hamlets, other settlements,
  suburbs, named and numbered roads (with their sections, one per place a
  road passes through, which is how most A and B roads are given) and
  railway stations: about 1.04 million of its 3.05 million features.
  Postcodes and natural features are left out. Names are found by their
  words and their place's, district's and county's, normalised (lower case,
  accents folded, apostrophes dropped, split at other punctuation), so the
  tile server matches typed words by prefix. The words table has about 5.2
  million rows, indexed by `(IN_NAME, NAME_RANK, WORD)` and
  `(NAME_ID, WORD)`. An import took about 12 minutes into MySQL here.
- **Greenspace and Built Up Areas** are read straight from their GeoPackages.
  Each area is stored twice, as Boundary-Line's are: outlines, so the tile
  server draws edges without lines along the squares' cuts, and filled
  pieces, so it fills areas without copying a large one into every square.
  Built Up Areas' two other tables, the built-up and non-built-up extents
  within each area, are not imported.

Zoomstack is read straight from its GeoPackage (no shapefiles). Its tables
are split into layers by the zooms they are drawn at, so a tile of the whole
country reads few features:

- **Kept in 100 km squares**, for zooms out: national parks, boundaries, and
  the National classes of surface water, woodland and urban areas
  (simplified to 50 m) and of waterlines (with Regional, simplified to 25 m).
- **Low zoom copies**: `zoomstack_land_low` (land joined into one area per
  100 km square, simplified to 100 m), `zoomstack_roads_national_low` (roads
  merged into lines per square by class, number and level, simplified to
  50 m) and `zoomstack_boundaries_low` (simplified to 50 m).
- **`zoomstack_names_major`** (countries, capitals, cities, towns, national
  parks) apart from the other names.
- Everything else as District is, by 10 km sub-square; areas (land, woodland,
  water, foreshore) clipped to each sub-square as filled pieces.

### OSData Copyright

All osdata is copyright © Crown: <https://www.ordnancesurvey.co.uk/business-government/licensing-agreements/copyright-acknowledgements>

* Contains OS data © Crown copyright [and database right] [year].
* Cynnwys data OS Ⓗ Hawlfraint y Goron [a hawliau cronfa ddata] OS [flwyddyn].

## Author

This software was engineered by David Boyle @ DB Technology Solutions Limited.
<admin@db-tech.co.uk> / <david@davidboyle.co.uk>

### Credits

Special thanks to [Chengze Yu](https://github.com/yuchengze) for help and moral support along the way
