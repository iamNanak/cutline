// Package httpapi exposes an ops.Registry over local HTTP for the editor UI:
//
//	GET  /v1/ops          the catalog (names, descriptions, JSON Schemas)
//	POST /v1/ops/{name}   run one operation; body = input JSON
//	GET  /healthz         liveness
//
// The server is meant to listen on 127.0.0.1 only. Because any web page can
// try to reach localhost, requests must also carry a loopback Host header
// (blocks DNS-rebinding) and, when a browser sends an Origin, a loopback
// Origin (blocks other sites calling the API).
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"

	"github.com/iamNanak/cutline/pkg/ops"
)

const maxBody = 1 << 20 // 1 MiB of JSON input is far more than any operation needs

// Handler returns the API handler.
func Handler(reg *ops.Registry, log *slog.Logger) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /v1/ops", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ops": reg.Catalog()})
	})
	mux.HandleFunc("POST /v1/ops/{name}", func(w http.ResponseWriter, r *http.Request) {
		op, ok := reg.Get(r.PathValue("name"))
		if !ok {
			writeError(w, ops.NotFound("unknown operation %q", r.PathValue("name")))
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			writeError(w, ops.Invalid("request body too large or unreadable"))
			return
		}
		out, err := op.Invoke(r.Context(), body)
		if err != nil {
			if ops.CodeOf(err) == ops.CodeInternal {
				log.Error("http op failed", "op", op.Name, "error", err)
			}
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"result": out})
	})
	return localOnly(mux)
}

func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackHost(r.Host) {
			writeJSON(w, http.StatusForbidden, errorBody(ops.CodeInvalidInput, "host not allowed"))
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || !isLoopbackHost(u.Host) {
				writeJSON(w, http.StatusForbidden, errorBody(ops.CodeInvalidInput, "origin not allowed"))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func isLoopbackHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func status(code ops.Code) int {
	switch code {
	case ops.CodeInvalidInput:
		return http.StatusBadRequest
	case ops.CodeNotFound:
		return http.StatusNotFound
	case ops.CodeFailedPrecondition:
		return http.StatusConflict
	case ops.CodeUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

func errorBody(code ops.Code, msg string) map[string]any {
	return map[string]any{"error": map[string]string{"code": string(code), "message": msg}}
}

func writeError(w http.ResponseWriter, err error) {
	code := ops.CodeOf(err)
	writeJSON(w, status(code), errorBody(code, ops.PublicMessage(err)))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil && !errors.Is(err, http.ErrHandlerTimeout) {
		slog.Debug("httpapi: write response", "error", err)
	}
}
