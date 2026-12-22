package osdata

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // as the code under test
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	"go-uk-maps-import/products"
)

// fakeOS is the OS downloads API, serving one product's list of downloads and
// the archives themselves.
type fakeOS struct {
	files     []File
	archives  map[string][]byte // by file name
	fetches   atomic.Int64
	wrongMD5s map[string]bool // archives listed with a checksum they do not have
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()

	var b bytes.Buffer

	w := zip.NewWriter(&b)

	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}

	sort.Strings(names)

	for _, n := range names {
		f, err := w.Create(n)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := f.Write([]byte(files[n])); err != nil {
			t.Fatal(err)
		}
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	return b.Bytes()
}

func md5hex(b []byte) string {
	s := md5.Sum(b) //nolint:gosec // as the code under test

	return hex.EncodeToString(s[:])
}

// serve starts the fake API, listing the archives given as downloads of
// product "Test", and points API at it for the test.
func (f *fakeOS) serve(t *testing.T) {
	t.Helper()

	var srv *httptest.Server

	mux := http.NewServeMux()
	mux.HandleFunc("/products/Test/downloads", func(w http.ResponseWriter, _ *http.Request) {
		list := make([]File, 0, len(f.files))
		for _, d := range f.files {
			d.URL = srv.URL + "/files/" + d.FileName
			if a, ok := f.archives[d.FileName]; ok && d.MD5 == "" {
				d.MD5 = md5hex(a)
				if f.wrongMD5s[d.FileName] {
					d.MD5 = md5hex(append([]byte("other"), a...))
				}
			}

			list = append(list, d)
		}

		if err := json.NewEncoder(w).Encode(list); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	mux.HandleFunc("/files/", func(w http.ResponseWriter, r *http.Request) {
		f.fetches.Add(1)

		a, ok := f.archives[strings.TrimPrefix(r.URL.Path, "/files/")]
		if !ok {
			http.NotFound(w, r)
			return
		}

		_, _ = w.Write(a)
	})

	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	before := API
	API = srv.URL + "/products"

	t.Cleanup(func() { API = before })
}

// A product's list, as the OS API gives it: GB and per-area downloads in
// several formats.
var testList = []File{
	{Format: "ESRI® Shapefile", Area: "GB", FileName: "gb_shp.zip"},
	{Format: "GeoPackage", Area: "GB", FileName: "gb.gpkg.zip"},
	{Format: "ESRI® Shapefile", Area: "SD", FileName: "sd_shp.zip"},
	{Format: "ESRI® Shapefile", Area: "SE", FileName: "se_shp.zip"},
	{Format: "GeoTIFF", Subformat: "Full Colour", Area: "SD", FileName: "sd_full.zip"},
	{Format: "GeoTIFF", Subformat: "Backdrop", Area: "SD", FileName: "sd_backdrop.zip"},
}

func TestListDownloads(t *testing.T) {
	f := &fakeOS{files: testList}
	f.serve(t)

	tests := []struct {
		d    products.Download
		want []string
	}{
		{products.Download{Product: "Test", Format: "ESRI® Shapefile", Area: "GB"}, []string{"gb_shp.zip"}},
		{products.Download{Product: "Test", Format: "ESRI® Shapefile"}, []string{"sd_shp.zip", "se_shp.zip"}}, // every area but GB
		{products.Download{Product: "Test", Format: "GeoTIFF", Subformat: "Full Colour"}, []string{"sd_full.zip"}},
	}

	for _, tt := range tests {
		got, err := ListDownloads(t.Context(), tt.d)
		if err != nil {
			t.Fatal(err)
		}

		names := make([]string, 0, len(got))
		for _, g := range got {
			names = append(names, g.FileName)
		}

		if strings.Join(names, ",") != strings.Join(tt.want, ",") {
			t.Errorf("%+v: %v, want %v", tt.d, names, tt.want)
		}
	}

	if _, err := ListDownloads(t.Context(), products.Download{Product: "Test", Format: "GML"}); !errors.Is(err, ErrNoDownloads) {
		t.Errorf("no GML downloads: error %v, want ErrNoDownloads", err)
	}
}

func vectorProduct() products.Product {
	return products.Product{ID: "test", Kind: products.Vector,
		Download: products.Download{Product: "Test", Format: "ESRI® Shapefile", Area: "GB"}}
}

func TestDownloadProduct(t *testing.T) {
	archive := zipOf(t, map[string]string{
		"Data/GB/county_region.shp": "shapes",
		"Data/GB/county_region.dbf": "attributes",
		"Doc/licence.txt":           "OGL",
	})

	f := &fakeOS{files: testList, archives: map[string][]byte{"gb_shp.zip": archive}}
	f.serve(t)

	dir := t.TempDir()
	zips, dest := filepath.Join(dir, "zip"), filepath.Join(dir, "boundaryline")

	if err := DownloadProduct(t.Context(), vectorProduct(), zips, dest); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]string{"Data/GB/county_region.shp": "shapes", "Doc/licence.txt": "OGL"} {
		got, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(name)))
		if err != nil || string(got) != want {
			t.Errorf("%s: %q, %v; want %q, its path kept", name, got, err, want)
		}
	}

	// downloaded again, the archive already there with the right checksum is
	// not fetched
	if err := DownloadProduct(t.Context(), vectorProduct(), zips, dest); err != nil {
		t.Fatal(err)
	}

	if n := f.fetches.Load(); n != 1 {
		t.Errorf("fetched %d times, want once", n)
	}
}

func TestDownloadChecksumMismatch(t *testing.T) {
	archive := zipOf(t, map[string]string{"data/a.shp": "x"})

	f := &fakeOS{files: testList, archives: map[string][]byte{"gb_shp.zip": archive}, wrongMD5s: map[string]bool{"gb_shp.zip": true}}
	f.serve(t)

	dir := t.TempDir()
	zips, dest := filepath.Join(dir, "zip"), filepath.Join(dir, "out")

	err := DownloadProduct(t.Context(), vectorProduct(), zips, dest)
	if !errors.Is(err, ErrChecksum) {
		t.Fatalf("error %v, want ErrChecksum", err)
	}

	// nothing is kept or unpacked
	left, _ := filepath.Glob(filepath.Join(zips, "*"))
	if len(left) != 0 {
		t.Errorf("left %v after a bad download", left)
	}

	if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("unpacked a bad download: %v", err)
	}
}

func TestDownloadRasterSheets(t *testing.T) {
	archive := zipOf(t, map[string]string{
		"OS VectorMap District (Full Colour Raster) SD/data/SD08.tif":  "sheet 08",
		"OS VectorMap District (Full Colour Raster) SD/data/SD09.TIF":  "sheet 09",
		"OS VectorMap District (Full Colour Raster) SD/doc/legend.tif": "a legend",
		"OS VectorMap District (Full Colour Raster) SD/readme.txt":     "readme",
	})

	f := &fakeOS{files: testList, archives: map[string][]byte{"sd_full.zip": archive}}
	f.serve(t)

	dir := t.TempDir()
	dest := filepath.Join(dir, "district-raster")

	p := products.Product{ID: "district-raster", Kind: products.Raster,
		Download: products.Download{Product: "Test", Format: "GeoTIFF", Subformat: "Full Colour"}}

	if err := DownloadProduct(context.Background(), p, filepath.Join(dir, "zip"), dest); err != nil {
		t.Fatal(err)
	}

	got, err := filepath.Glob(filepath.Join(dest, "*"))
	if err != nil {
		t.Fatal(err)
	}

	for i := range got {
		got[i] = filepath.Base(got[i])
	}

	// the sheets alone, each straight in the folder
	if strings.Join(got, ",") != "SD08.tif,SD09.TIF" {
		t.Errorf("unpacked %v, want the two sheets alone", got)
	}
}

func TestUnpackRejectsEscapingPaths(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "bad.zip")

	if err := os.WriteFile(archive, zipOf(t, map[string]string{"../../escape.txt": "x"}), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := unpack(archive, filepath.Join(dir, "out"), false); !errors.Is(err, errUnsafePath) {
		t.Fatalf("error %v, want errUnsafePath", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "escape.txt")); err == nil {
		t.Error("an entry escaped the destination")
	}
}
