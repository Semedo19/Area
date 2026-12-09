// Package apidocs serves the description of the public API and its browsable
// interface, Swagger UI (ADR 0018). Both are embedded in the binary: the
// interface never loads anything from another site.
package apidocs

import (
	"embed"
	"io/fs"
	"net/http"
)

// The description is contracts/openapi.yaml, copied as is, and the Swagger UI
// files come from the release pinned in package-lock.json, checked against its
// integrity hash. Both are produced by go generate (gen_assets.go) and never
// committed. Each file is named, so that a partial generation does not
// compile: keep this list in step with keep in gen_assets.go.
//go:generate go run gen_assets.go

//go:embed openapi.yaml
//go:embed ui/index.html ui/init.js
//go:embed ui/swagger-ui-bundle.js ui/swagger-ui.css
//go:embed ui/swagger-ui-LICENSE ui/swagger-ui-NOTICE ui/swagger-ui-bundle.js.LICENSE.txt
var files embed.FS

// Paths of the description and of the interface, next to the API (/api).
const (
	DescriptionPath = "/api/openapi.yaml"
	InterfacePath   = "/api/docs/"
)

// contentSecurityPolicy only allows the files served here. Swagger UI sets
// style attributes, hence 'unsafe-inline' for styles only; no script is
// inline.
const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// Register adds the description and the interface to mux. They are not
// operations of the contract: no client calls them (ADR 0015).
func Register(mux *http.ServeMux) {
	description, err := files.ReadFile("openapi.yaml")
	if err != nil {
		panic("apidocs: openapi.yaml is not embedded: " + err.Error())
	}
	ui, err := fs.Sub(files, "ui")
	if err != nil {
		panic("apidocs: ui is not embedded: " + err.Error())
	}

	mux.HandleFunc("GET "+DescriptionPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(description)
	})
	mux.Handle("GET /api/docs", http.RedirectHandler(InterfacePath, http.StatusMovedPermanently))
	interfaceFiles := http.StripPrefix(InterfacePath, http.FileServerFS(ui))
	mux.Handle("GET "+InterfacePath, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		interfaceFiles.ServeHTTP(w, r)
	}))
}
