package httpapi

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
)

const openAPIDocHTML = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>Restaurant API Documentation</title>
    <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
  </head>
  <body>
    <div id="swagger-ui"></div>
    <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
    <script>
      window.ui = SwaggerUIBundle({
        url: "/openapi.yaml",
        dom_id: "#swagger-ui",
        deepLinking: true,
        persistAuthorization: true
      });
    </script>
  </body>
</html>`

func registerOpenAPIRoutes(mux *http.ServeMux, logger *slog.Logger) {
	mux.HandleFunc("GET /docs", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/docs/", http.StatusPermanentRedirect)
	})
	mux.HandleFunc("GET /docs/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy",
			"default-src 'none'; script-src 'self' 'unsafe-inline' https://unpkg.com; "+
				"style-src 'self' 'unsafe-inline' https://unpkg.com; "+
				"img-src 'self' data: https://unpkg.com; "+
				"font-src 'self' data: https://unpkg.com; "+
				"connect-src 'self'; frame-ancestors 'none'")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(openAPIDocHTML))
	})
	mux.HandleFunc("GET /openapi.yaml", openAPISpecHandler(logger))
}

func openAPISpecHandler(logger *slog.Logger) http.HandlerFunc {
	specPath := findOpenAPISpec()
	return func(w http.ResponseWriter, r *http.Request) {
		if specPath == "" {
			logger.Error("OpenAPI specification is missing")
			writeMappedError(w, r, logger, &APIError{
				Status:  http.StatusNotFound,
				Code:    "OPENAPI_SPEC_NOT_FOUND",
				Message: "OpenAPI specification is unavailable.",
			})
			return
		}

		spec, err := os.ReadFile(specPath)
		if err != nil {
			logger.Error("read OpenAPI specification", "error", err)
			writeMappedError(w, r, logger, &APIError{
				Status:  http.StatusInternalServerError,
				Code:    "OPENAPI_SPEC_READ_FAILED",
				Message: "OpenAPI specification could not be read.",
			})
			return
		}

		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(spec)
	}
}

func findOpenAPISpec() string {
	candidates := []string{}
	if configured := os.Getenv("OPENAPI_SPEC_PATH"); configured != "" {
		candidates = append(candidates, configured)
	}
	candidates = append(candidates,
		"openapi.yaml",
		"../../openapi.yaml",
		filepath.Join(filepath.Dir(os.Args[0]), "openapi.yaml"),
		"/app/openapi.yaml",
	)

	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if _, err := os.Stat(candidate); err == nil {
			if absolute, err := filepath.Abs(candidate); err == nil {
				return absolute
			}
			return candidate
		}
	}
	return ""
}
