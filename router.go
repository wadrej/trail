package trail

import (
	"net/http"
	"slices"
	"strings"
)

// Router is a simple HTTP router with support for route grouping and middleware.
type Router struct {
	*http.ServeMux
	prefix      string
	routes      []Route
	middlewares []func(http.Handler) http.Handler
	parent      *Router
}

// ensure router implements http.Handler.
var _ http.Handler = (*Router)(nil)

// New creates a new Router instance.
func New() *Router {
	return &Router{
		ServeMux:    http.NewServeMux(),
		prefix:      "",
		routes:      nil,
		middlewares: nil,
		parent:      nil,
	}
}

// Route represents a registered route in the router.
type Route struct {
	method string
	path   string
}

// String returns the canonical representation of the route.
func (r Route) String() string {
	return r.method + " " + r.path
}

// RouteBuilder helps in building routes with method, path, and middlewares.
type RouteBuilder struct {
	router      *Router
	path        string
	method      string
	middlewares []func(http.Handler) http.Handler
}

// With adds middlewares to the route and returns the route builder for chaining.
func (rb *RouteBuilder) With(middlewares ...func(http.Handler) http.Handler) *RouteBuilder {
	rb.middlewares = append(rb.middlewares, filterMiddlewares(middlewares)...)
	return rb
}

// Handler sets the handler for the route and registers it with the router.
func (rb *RouteBuilder) Handler(handler http.HandlerFunc) {
	if handler == nil {
		return
	}

	rb.router.addRoute(rb.method, rb.path, handler, rb.middlewares...)
}

// Group creates a route group with the provided prefix and optional middlewares.
func (r *Router) Group(prefix string, middlewares ...func(http.Handler) http.Handler) *Router {
	return &Router{
		ServeMux:    r.ServeMux,
		prefix:      combinePrefix(r.prefix, prefix),
		middlewares: append(slices.Clone(r.middlewares), filterMiddlewares(middlewares)...),
		parent:      r,
	}
}

// Bind binds an external router to the current router under the specified prefix.
func (r *Router) Bind(prefix string, external *Router) *Router {
	if external == nil {
		return r
	}

	// build the full prefix
	prefix = combinePrefix(r.prefix, prefix)

	root := r.root()

	// merge routes from external router into root
	for _, route := range external.Routes() {
		root.routes = append(root.routes, Route{
			method: route.method,
			path:   prefix + route.path,
		})
	}

	target := prefix
	if target == "" {
		target = "/"
	}

	r.mount(target, external, r.middlewares)
	return r
}

// Mount mounts an external http.Handler to the router under the specified prefix.
func (r *Router) Mount(prefix string, handler http.Handler, middlewares ...func(http.Handler) http.Handler) *Router {
	if handler == nil {
		return r
	}

	prefix = combinePrefix(r.prefix, prefix)

	root := r.root()
	// add a route for the mounted handler
	target := prefix
	if target == "" {
		target = "/"
	}

	root.routes = append(root.routes, Route{
		method: "*",
		path:   target,
	})

	root.mount(target, handler, append(slices.Clone(r.middlewares), filterMiddlewares(middlewares)...))
	return r
}

// Use adds middleware(s) to the router and returns the router for chaining.
func (r *Router) Use(middlewares ...func(http.Handler) http.Handler) *Router {
	if len(middlewares) == 0 {
		return r
	}

	r.middlewares = append(r.middlewares, filterMiddlewares(middlewares)...)
	return r
}

// Routes returns all registered routes in the router.
func (r Router) Routes() []Route {
	return r.root().routes
}

// Route creates a new route builder for the specified method and path.
func (r *Router) Route(method, path string) *RouteBuilder {
	return &RouteBuilder{
		router: r,
		method: method,
		path:   path,
	}
}

// Handle registers the handler for the given pattern.
func (r *Router) Handle(pattern string, handler http.Handler) {
	if pattern == "" || handler == nil {
		return
	}

	// parse method and path from pattern
	method, path := parsePattern(pattern)

	// wrap the handler to match http.HandlerFunc signature
	// and register the route
	r.addRoute(method, path, func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r)
	})
}

// HandleFunc registers the handler function for the given pattern.
func (r *Router) HandleFunc(pattern string, handler http.HandlerFunc) {
	if pattern == "" || handler == nil {
		return
	}

	// parse method and path from pattern
	method, path := parsePattern(pattern)
	// register the route
	r.addRoute(method, path, handler)
}

func parsePattern(pattern string) (method, path string) {
	parts := strings.SplitN(pattern, " ", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return http.MethodGet, parts[0]
}

func (r *Router) addRoute(
	method,
	path string,
	handler http.HandlerFunc,
	middlewares ...func(http.Handler) http.Handler,
) {
	if method == "" || handler == nil {
		return
	}

	fullPath := fullPath(
		r.prefix,
		normalizePath(r.prefix, path),
	)

	pattern := method + " " + fullPath
	if strings.HasSuffix(fullPath, "/") {
		pattern += "{$}"
	} else {
		pattern = strings.TrimRight(pattern, "/")
	}

	root := r.root()

	root.routes = append(root.routes, Route{
		method: method,
		path:   fullPath,
	})

	root.ServeMux.HandleFunc(
		pattern,
		chain(handler, filterMiddlewares(slices.Concat(middlewares, r.middlewares))...).ServeHTTP,
	)
}

func (r *Router) root() *Router {
	current := r
	for current.parent != nil {
		current = current.parent
	}
	return current
}

func (r *Router) mount(prefix string, handler http.Handler, middlewares []func(http.Handler) http.Handler) {
	root := r.root()

	middlewares = filterMiddlewares(middlewares)

	if prefix == "/" {
		// for root pattern, mount directly with middlewares
		root.ServeMux.Handle("/", chain(handler, middlewares...))
		return
	}

	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}

	// exact pattern to match
	pattern := strings.TrimSuffix(prefix, "/")

	// wrap handler with middlewares and strip prefix
	handler = chain(http.StripPrefix(pattern, handler), middlewares...)

	// register the main pattern with trailing slash
	root.ServeMux.Handle(prefix, handler)

	// also register without trailing slash for exact matches
	// redirect to the version with trailing slash
	// to ensure consistent URL structure
	if pattern != "" && pattern != "/" {
		root.ServeMux.Handle(pattern, http.RedirectHandler(prefix, http.StatusTemporaryRedirect))
	}
}

func filterMiddlewares(middlewares []func(http.Handler) http.Handler) []func(http.Handler) http.Handler {
	filtered := make([]func(http.Handler) http.Handler, 0, len(middlewares))
	for _, mw := range middlewares {
		if mw != nil {
			filtered = append(filtered, mw)
		}
	}
	return filtered
}

func chain(h http.Handler, middlewares ...func(http.Handler) http.Handler) http.Handler {
	for i := range middlewares {
		h = middlewares[len(middlewares)-1-i](h)
	}
	return h
}

func cleanPrefix(prefix string) string {
	if prefix == "" || prefix == "/" {
		return ""
	}
	if !strings.HasPrefix(prefix, "/") {
		prefix = "/" + prefix
	}
	return strings.TrimRight(prefix, "/")
}

func combinePrefix(base, child string) string {
	base = cleanPrefix(base)
	child = cleanPrefix(child)

	if base == "" {
		return child
	}
	if child == "" {
		return base
	}
	return base + child
}

func normalizePath(prefix, path string) string {
	if path == "" {
		return "/"
	}

	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	prefix = cleanPrefix(prefix)
	if prefix == "" {
		return path
	}

	switch {
	case path == prefix:
		return "/"
	case strings.HasPrefix(path, prefix+"/"):
		return path[len(prefix):]
	default:
		return path
	}
}

func fullPath(prefix, path string) string {
	if path == "" {
		return ""
	}
	prefix = cleanPrefix(prefix)
	if prefix == "" {
		return path
	}
	if path == "/" {
		return prefix + "/"
	}
	return prefix + path
}

// GET adds a GET route to the router.
func (r *Router) GET(path string, handler http.HandlerFunc, middlewares ...func(http.Handler) http.Handler) *Router {
	r.addRoute(http.MethodGet, path, handler, middlewares...)
	return r
}

// POST adds a POST route to the router.
func (r *Router) POST(path string, handler http.HandlerFunc, middlewares ...func(http.Handler) http.Handler) *Router {
	r.addRoute(http.MethodPost, path, handler, middlewares...)
	return r
}

// PUT adds a PUT route to the router.
func (r *Router) PUT(path string, handler http.HandlerFunc, middlewares ...func(http.Handler) http.Handler) *Router {
	r.addRoute(http.MethodPut, path, handler, middlewares...)
	return r
}

// PATCH adds a PATCH route to the router.
func (r *Router) PATCH(path string, handler http.HandlerFunc, middlewares ...func(http.Handler) http.Handler) *Router {
	r.addRoute(http.MethodPatch, path, handler, middlewares...)
	return r
}

// DELETE adds a DELETE route to the router.
func (r *Router) DELETE(path string, handler http.HandlerFunc, middlewares ...func(http.Handler) http.Handler) *Router {
	r.addRoute(http.MethodDelete, path, handler, middlewares...)
	return r
}
