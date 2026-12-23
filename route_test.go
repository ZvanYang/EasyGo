package easygo

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime/debug"
	"testing"
)

func TestRouterServeHTTPRegisteredRouteWithMiddleware(t *testing.T) {
	router := NewRouter()

	var order []string
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "mw1-before")
			w.Header().Set("X-Middleware-1", "applied")
			next.ServeHTTP(w, r)
			order = append(order, "mw1-after")
		})
	})
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "mw2-before")
			w.Header().Set("X-Middleware-2", "applied")
			next.ServeHTTP(w, r)
			order = append(order, "mw2-after")
		})
	})

	router.Add("/ping", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		order = append(order, "handler")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("pong"))
	}))

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
	if rec.Body.String() != "pong" {
		t.Fatalf("expected body %q, got %q", "pong", rec.Body.String())
	}
	if rec.Header().Get("X-Middleware-1") != "applied" {
		t.Fatalf("expected X-Middleware-1 header to be applied")
	}
	if rec.Header().Get("X-Middleware-2") != "applied" {
		t.Fatalf("expected X-Middleware-2 header to be applied")
	}

	expectedOrder := []string{"mw1-before", "mw2-before", "handler", "mw2-after", "mw1-after"}
	if len(order) != len(expectedOrder) {
		t.Fatalf("expected middleware order %v, got %v", expectedOrder, order)
	}
	for i := range expectedOrder {
		if order[i] != expectedOrder[i] {
			t.Fatalf("expected middleware order %v, got %v", expectedOrder, order)
		}
	}
}

func TestRouterServeHTTPUnregisteredRouteReturns404(t *testing.T) {
	router := NewRouter()
	router.Add("/ping", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/unknown", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d", http.StatusNotFound, rec.Code)
	}
}

func TestRouterServeHTTPEdgeCases(t *testing.T) {
	t.Run("zero-value router returns 404", func(t *testing.T) {
		var router Router
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected status %d, got %d", http.StatusNotFound, rec.Code)
		}
	})

	t.Run("nil router returns 404", func(t *testing.T) {
		var router *Router
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected status %d, got %d", http.StatusNotFound, rec.Code)
		}
	})

	t.Run("nil request URL returns 404", func(t *testing.T) {
		router := NewRouter()
		req := &http.Request{}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected status %d, got %d", http.StatusNotFound, rec.Code)
		}
	})

	t.Run("nil handler entry in mux returns 404", func(t *testing.T) {
		router := NewRouter()
		router.mux["/nil"] = nil

		req := httptest.NewRequest(http.MethodGet, "/nil", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected status %d, got %d", http.StatusNotFound, rec.Code)
		}
	})

	t.Run("Add initializes nil mux on zero-value router", func(t *testing.T) {
		var router Router
		router.Add("/hello", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("world"))
		}))

		req := httptest.NewRequest(http.MethodGet, "/hello", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || rec.Body.String() != "world" {
			t.Fatalf("expected 200 world, got %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("Add rejects nil and self-referential handlers", func(t *testing.T) {
		router := NewRouter()
		router.Add("/nil", nil)
		router.Add("/self", router)

		for _, path := range []string{"/nil", "/self"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusNotFound {
				t.Fatalf("path %s: expected status %d, got %d", path, http.StatusNotFound, rec.Code)
			}
		}
	})
}

func TestRouterHTTPServerNoStackOverflow(t *testing.T) {
	prevMaxStack := debug.SetMaxStack(1 << 20)
	defer debug.SetMaxStack(prevMaxStack)

	router := NewRouter()
	router.Add("/ping", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("pong"))
	}))

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	server := &http.Server{Handler: router}
	go func() {
		_ = server.Serve(ln)
	}()
	defer server.Close()

	baseURL := "http://" + ln.Addr().String()

	resp, err := http.Get(baseURL + "/ping")
	if err != nil {
		t.Fatalf("GET /ping failed: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("reading /ping response body failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /ping: expected status %d, got %d", http.StatusOK, resp.StatusCode)
	}
	if string(body) != "pong" {
		t.Fatalf("GET /ping: expected body %q, got %q", "pong", string(body))
	}

	// Verify server stays alive and returns 404 for unregistered paths.
	resp404, err := http.Get(baseURL + "/missing")
	if err != nil {
		t.Fatalf("GET /missing failed: %v", err)
	}
	resp404.Body.Close()
	if resp404.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /missing: expected status %d, got %d", http.StatusNotFound, resp404.StatusCode)
	}
}
