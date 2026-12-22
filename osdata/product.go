package osdata

import (
	"archive/zip"
	"context"
	"crypto/md5" //nolint:gosec // OS publishes MD5s; this checks a download, it is not security
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/db-tech-uk/go-logger/logger"

	"go-uk-maps-import/products"
)

// API is the OS downloads API's products address; tests point it elsewhere.
var API = "https://api.os.uk/downloads/v1/products"

var (
	// ErrChecksum is wrapped by the error for a download whose MD5 differs
	// from the one OS publishes.
	ErrChecksum = errors.New("download checksum does not match")
	// ErrNoDownloads is wrapped by the error for a product with no downloads
	// in the format asked for.
	ErrNoDownloads = errors.New("no downloads match")

	errUnsafePath = errors.New("archive entry outside the destination")
)

// File is one download the OS downloads API lists for a product.
type File struct {
	MD5       string `json:"md5"`
	Size      int64  `json:"size"`
	URL       string `json:"url"`
	Format    string `json:"format"`
	Subformat string `json:"subformat"`
	Area      string `json:"area"`
	FileName  string `json:"fileName"`
}

var client = &http.Client{}

// ListDownloads is the product's downloads in its format, subformat and area:
// GB's alone, or with no area named, every area but GB.
func ListDownloads(ctx context.Context, d products.Download) ([]File, error) {
	u := fmt.Sprintf("%s/%s/downloads", API, url.PathEscape(d.Product))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}

	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("listing %v downloads: %w", d.Product, err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("listing %v downloads: %v", d.Product, res.Status)
	}

	var all []File
	if err := json.NewDecoder(res.Body).Decode(&all); err != nil {
		return nil, fmt.Errorf("listing %v downloads: %w", d.Product, err)
	}

	var files []File

	for _, f := range all {
		switch {
		case f.Format != d.Format:
		case d.Subformat != "" && f.Subformat != d.Subformat:
		case d.Area == "" && f.Area == "GB":
		case d.Area != "" && f.Area != d.Area:
		default:
			files = append(files, f)
		}
	}

	if len(files) == 0 {
		return nil, fmt.Errorf("%w: %v in %q %q", ErrNoDownloads, d.Product, d.Format, d.Subformat)
	}

	return files, nil
}

// DownloadProduct fetches a product's downloads into zipFolder, skipping any
// already there with the right checksum, and unpacks them into destFolder:
// all of a vector product's files, keeping their paths, or a raster
// product's GeoTIFF sheets.
func DownloadProduct(ctx context.Context, p products.Product, zipFolder, destFolder string) error {
	files, err := ListDownloads(ctx, p.Download)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(zipFolder, 0o755); err != nil {
		return err
	}

	for _, f := range files {
		archive := filepath.Join(zipFolder, filepath.Base(f.FileName))

		if sum, err := fileMD5(archive); err == nil && sum == f.MD5 {
			logger.Log(logger.LVL_APP, fmt.Sprintf("%v: %v already downloaded", p.ID, f.FileName))
		} else if err := fetch(ctx, f, archive); err != nil {
			return fmt.Errorf("%v: %w", p.ID, err)
		}

		if err := unpack(archive, destFolder, p.Kind == products.Raster); err != nil {
			return fmt.Errorf("%v: unpacking %v: %w", p.ID, f.FileName, err)
		}
	}

	return nil
}

// fetch downloads f to path, through a temporary file, and checks its MD5.
func fetch(ctx context.Context, f File, path string) error {
	logger.Log(logger.LVL_APP, fmt.Sprintf("Downloading %v [%.1f MB]", f.FileName, float64(f.Size)/1e6))

	start := time.Now()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return err
	}

	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("downloading %v: %w", f.FileName, err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("downloading %v: %v", f.FileName, res.Status)
	}

	tmp := path + ".tmp"

	out, err := os.Create(tmp)
	if err != nil {
		return err
	}

	h := md5.New() //nolint:gosec // see the import

	if _, err := io.Copy(io.MultiWriter(out, h), res.Body); err != nil {
		out.Close()
		os.Remove(tmp)

		return fmt.Errorf("downloading %v: %w", f.FileName, err)
	}

	if err := out.Close(); err != nil {
		return err
	}

	if sum := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(sum, f.MD5) {
		os.Remove(tmp)

		return fmt.Errorf("%w: %v is %v, OS publishes %v", ErrChecksum, f.FileName, sum, f.MD5)
	}

	logger.Log(logger.LVL_APP, fmt.Sprintf("Downloaded %v in %v, checksum verified", f.FileName, time.Since(start).Round(time.Second)))

	return os.Rename(tmp, path)
}

func fileMD5(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := md5.New() //nolint:gosec // see the import
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

// unpack extracts an archive into dest: every file, keeping its path, or with
// sheets, only GeoTIFFs, each directly in dest.
func unpack(archive, dest string, sheets bool) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()

	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}

	n := 0

	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}

		name := filepath.FromSlash(f.Name)

		if sheets {
			ext := strings.ToLower(filepath.Ext(name))
			if (ext != ".tif" && ext != ".tiff") || !strings.Contains(strings.ToLower(f.Name), "/data/") {
				continue // legends and other documents
			}

			name = filepath.Base(name)
		}

		target := filepath.Join(dest, name)
		if rel, err := filepath.Rel(dest, target); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("%w: %v", errUnsafePath, f.Name)
		}

		if err := extract(f, target); err != nil {
			return err
		}

		n++
	}

	logger.Log(logger.LVL_APP, fmt.Sprintf("Unpacked %d files from %v into %v", n, filepath.Base(archive), dest))

	return nil
}

func extract(f *zip.File, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}

	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(target)
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, in); err != nil { //nolint:gosec // OS archives, of known size
		out.Close()

		return err
	}

	return out.Close()
}
