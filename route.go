package easygo

import "net/http"

type Middleware func(next http.Handler) http.Handler

type Router struct {
	middlewareChain []Middleware
	mux             map[string]http.Handler
}

func (r *Router) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if r == nil || r.mux == nil || request == nil || request.URL == nil {
		http.NotFound(writer, request)
		return
	}

	handler, ok := r.mux[request.URL.Path]
	if !ok || handler == nil || handler == r {
		http.NotFound(writer, request)
		return
	}

	handler.ServeHTTP(writer, request)
}

func NewRouter() *Router {
	return &Router{
		mux: make(map[string]http.Handler),
	}
}

func (r *Router) Use(m Middleware) {
	r.middlewareChain = append(r.middlewareChain, m)
}

func (r *Router) Add(route string, h http.Handler) {
	if r == nil || h == nil || h == r {
		return
	}
	if r.mux == nil {
		r.mux = make(map[string]http.Handler)
	}

	var mergeHandler = h
	for i := len(r.middlewareChain) - 1; i >= 0; i-- {
		if r.middlewareChain[i] == nil {
			continue
		}
		mergeHandler = r.middlewareChain[i](mergeHandler)
	}
	if mergeHandler == nil || mergeHandler == r {
		return
	}

	r.mux[route] = mergeHandler
}
