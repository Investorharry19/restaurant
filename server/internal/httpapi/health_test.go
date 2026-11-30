package httpapi

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeReadinessChecker struct {
	err error
}

func (f fakeReadinessChecker) PingContext(context.Context) error {
	return f.err
}

func TestHealthHandlerReturnsStandardSuccessEnvelope(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := healthHandler(logger)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if !strings.Contains(recorder.Body.String(), `"success":true`) {
		t.Fatalf("body = %q, want success envelope", recorder.Body.String())
	}
}

func TestReadinessHandlerDoesNotExposeDatabaseErrors(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	handler := readinessHandler(logger, fakeReadinessChecker{
		err: errors.New("private database connection detail"),
	})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusServiceUnavailable)
	}
	if strings.Contains(recorder.Body.String(), "private database connection detail") {
		t.Fatalf("response leaked internal database error: %q", recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"code":"SERVICE_NOT_READY"`) {
		t.Fatalf("body = %q, want stable readiness error code", recorder.Body.String())
	}
	if !strings.Contains(logs.String(), "private database connection detail") {
		t.Fatalf("logs = %q, want readiness failure details", logs.String())
	}
}

func TestUnknownAPIRoutesUseTheStandardErrorEnvelope(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewHandler(nil, logger, nil, false)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/missing", nil))

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
	if !strings.Contains(recorder.Body.String(), `"code":"NOT_FOUND"`) {
		t.Fatalf("body = %q, want standard API error envelope", recorder.Body.String())
	}
}

func TestOpenAPIDocumentationRoutes(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewHandler(nil, logger, nil, false)

	docsRecorder := httptest.NewRecorder()
	handler.ServeHTTP(docsRecorder, httptest.NewRequest(http.MethodGet, "/docs/", nil))
	if docsRecorder.Code != http.StatusOK {
		t.Fatalf("docs status = %d, want %d", docsRecorder.Code, http.StatusOK)
	}
	if !strings.Contains(docsRecorder.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("docs content type = %q, want text/html", docsRecorder.Header().Get("Content-Type"))
	}
	if !strings.Contains(docsRecorder.Body.String(), "SwaggerUIBundle") {
		t.Fatalf("docs body does not contain Swagger UI")
	}

	specRecorder := httptest.NewRecorder()
	handler.ServeHTTP(specRecorder, httptest.NewRequest(http.MethodGet, "/openapi.yaml", nil))
	if specRecorder.Code != http.StatusOK {
		t.Fatalf("OpenAPI spec status = %d, want %d; body = %q", specRecorder.Code, http.StatusOK, specRecorder.Body.String())
	}
	if !strings.Contains(specRecorder.Header().Get("Content-Type"), "application/yaml") {
		t.Fatalf("OpenAPI spec content type = %q, want application/yaml", specRecorder.Header().Get("Content-Type"))
	}
	if !strings.Contains(specRecorder.Body.String(), "openapi:") {
		t.Fatalf("OpenAPI spec body is invalid")
	}
}
