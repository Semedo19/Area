//go:build ignore

// Run by go generate in internal/apidocs. It downloads the Swagger UI files of
// the release pinned in package-lock.json, checked against the integrity hash
// recorded there, then copies contracts/openapi.yaml. The output is never
// committed (ADR 0018).
//
// package.json and package-lock.json are never installed: they only pin the
// release, so that Dependabot sees it and proposes its upgrades. To upgrade by
// hand: npm install --package-lock-only --ignore-scripts swagger-ui-dist@<version>
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Files kept from the release, and their name in ui/. The licences travel
// with the code, as Apache-2.0 requires. apidocs.go embeds each of them by
// name: keep both lists in step.
var keep = map[string]string{
	"package/swagger-ui-bundle.js":             "swagger-ui-bundle.js",
	"package/swagger-ui.css":                   "swagger-ui.css",
	"package/LICENSE":                          "swagger-ui-LICENSE",
	"package/NOTICE":                           "swagger-ui-NOTICE",
	"package/swagger-ui-bundle.js.LICENSE.txt": "swagger-ui-bundle.js.LICENSE.txt",
}

// witness records the integrity of the files in ui/, so that a contract
// change does not download the same release again.
const witness = "ui/swagger-ui-integrity"

func main() {
	// Swagger UI first: if the download fails, openapi.yaml is not refreshed
	// either, and a fresh clone still does not compile.
	if err := fetchSwaggerUI(); err != nil {
		log.Fatal(err)
	}
	if err := copyFile("../../../contracts/openapi.yaml", "openapi.yaml"); err != nil {
		log.Fatal(err)
	}
}

type release struct{ tarball, integrity string }

// pinnedRelease reads the release of swagger-ui-dist from package-lock.json.
func pinnedRelease() (release, error) {
	data, err := os.ReadFile("package-lock.json")
	if err != nil {
		return release{}, err
	}
	var lock struct {
		Packages map[string]struct {
			Resolved  string `json:"resolved"`
			Integrity string `json:"integrity"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		return release{}, fmt.Errorf("package-lock.json: %w", err)
	}
	pkg, ok := lock.Packages["node_modules/swagger-ui-dist"]
	if !ok || !strings.HasPrefix(pkg.Resolved, "https://registry.npmjs.org/") ||
		!strings.HasPrefix(pkg.Integrity, "sha512-") {
		return release{}, errors.New("package-lock.json: no swagger-ui-dist from the npm registry with a sha512 integrity")
	}
	return release{tarball: pkg.Resolved, integrity: pkg.Integrity}, nil
}

func fetchSwaggerUI() error {
	pinned, err := pinnedRelease()
	if err != nil {
		return err
	}
	if upToDate(pinned.integrity) {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, pinned.tarball, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(request)
	if err != nil {
		return fmt.Errorf("download swagger-ui-dist: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download swagger-ui-dist: %s", resp.Status)
	}
	tarball, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return fmt.Errorf("download swagger-ui-dist: %w", err)
	}

	sum := sha512.Sum512(tarball)
	got := "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
	if subtle.ConstantTimeCompare([]byte(got), []byte(pinned.integrity)) != 1 {
		return fmt.Errorf("swagger-ui-dist: integrity mismatch, got %s", got)
	}

	files, err := extract(tarball)
	if err != nil {
		return err
	}
	// Written only once every file is read and checked.
	_ = os.Remove(witness)
	for name, data := range files {
		if err := os.WriteFile(filepath.Join("ui", name), data, 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(witness, []byte(pinned.integrity+"\n"), 0o644)
}

// upToDate reports whether ui/ already holds every file of this release.
func upToDate(integrity string) bool {
	recorded, err := os.ReadFile(witness)
	if err != nil || strings.TrimSpace(string(recorded)) != integrity {
		return false
	}
	for _, name := range keep {
		if _, err := os.Stat(filepath.Join("ui", name)); err != nil {
			return false
		}
	}
	return true
}

func extract(tarball []byte) (map[string][]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(tarball))
	if err != nil {
		return nil, err
	}
	archive := tar.NewReader(gz)
	files := map[string][]byte{}
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		name, ok := keep[header.Name]
		if !ok {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(archive, 16<<20))
		if err != nil {
			return nil, err
		}
		files[name] = data
	}
	if len(files) != len(keep) {
		return nil, fmt.Errorf("swagger-ui-dist: %d of %d files found", len(files), len(keep))
	}
	return files, nil
}

func copyFile(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, 0o644)
}
