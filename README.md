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
./go-uk-maps-import -v -download -products district-raster,raster-250k -rasterfolder /data/rasters
./go-uk-maps-import -v -dbengine mysql -dbport 3308 -countsonly -products district,boundaryline,openrivers
```

### Products

`-products` names the products to work on, comma-separated; without it, the
importer works on District alone, as it always has.

| Product | OS product | Kind | Stored as |
|---|---|---|---|
| `district` | VectorMap District, a download per 100 km square | vector | a database per layer (`road`, `woodland`…), as before |
| `boundaryline` | Boundary-Line, GB | vector | `boundaryline_<layer>`: outlines clipped to 10 km squares; `boundaryline_<layer>_polygon`: whole areas |
| `openrivers` | Open Rivers, GB | vector | `openrivers_watercourse_link` |
| `district-raster` | VectorMap District raster (Full Colour GeoTIFF), per 100 km square | raster | GeoTIFF sheets in `<rasterfolder>/district-raster` |
| `raster-250k` | 1:250 000 Scale Colour Raster, GB | raster | GeoTIFF sheets in `<rasterfolder>/raster-250k` |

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
- **Rasters** are placed, not imported: only their GeoTIFF sheets are
  unpacked, into a folder per product under `-rasterfolder` (default
  `resources/mapdata-source-files/raster`), and no database is needed. Point
  the tile server's raster sources at those folders.
- **Boundary-Line** has 18 layers. Each area layer is stored twice: its
  outlines, clipped to the 10 km squares they cross (a row per piece, with
  an id of its own), which the tile server draws; and its whole areas, once
  per 100 km square they touch. Storing large areas whole in every 10 km
  square, as District's layers are, would take about 180 GB. High water is
  stored as lines alone.
- **Row counts.** `-countsonly` reports rows per product, and needs no data
  folder.

### OSData Copyright

All osdata is copyright © Crown: <https://www.ordnancesurvey.co.uk/business-government/licensing-agreements/copyright-acknowledgements>

* Contains OS data © Crown copyright [and database right] [year].
* Cynnwys data OS Ⓗ Hawlfraint y Goron [a hawliau cronfa ddata] OS [flwyddyn].

## Author

This software was engineered by David Boyle @ DB Technology Solutions Limited.
<admin@db-tech.co.uk> / <david@davidboyle.co.uk>

### Credits

Special thanks to [Chengze Yu](https://github.com/yuchengze) for help and moral support along the way
