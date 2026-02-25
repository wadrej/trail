package trail

import (
	"net/http"
	"slices"
	"strings"
)

// Router is a simple HTTP router with support for route grouping and middleware.
type Router struct {
	mux         *http.ServeMux
	prefix      string
	routes      []Route
	middlewares []func(http.Handler) http.Handler
	parent      *Router
	sealed      bool
}

// ensure router implements http.Handler.
var _ http.Handler = (*Router)(nil)

// New creates a new Router instance.
func New() *Router {
	return &Router{
		mux: http.NewServeMux(),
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

// Method returns the HTTP method of the route, or "*" for method-agnostic routes.
func (r Route) Method() string {
	return r.method
}

// Path returns the registered path of the route.
func (r Route) Path() string {
	return r.path
}

// Group creates a route group with the provided prefix and optional middlewares.
func (r *Router) Group(prefix string, middlewares ...func(http.Handler) http.Handler) *Router {
	// prevent adding middlewares to parent after grouping
	r.sealed = true

	return &Router{
		mux:         r.mux,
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

	if external.parent != nil {
		panic("trail: bind requires a root router, not a sub-group")
	}

	// prevent adding middlewares to parent after grouping
	r.sealed = true

	// build the full prefix
	prefix = combinePrefix(r.prefix, prefix)

	root := r.root()

	// merge routes from external router into root
	for _, route := range external.Routes() {
		fullRoutePath := prefix + route.path
		for _, existing := range root.routes {
			if existing.method == route.method && existing.path == fullRoutePath {
				panic("trail: route already exists: " + route.method + " " + fullRoutePath)
			}
		}
		root.routes = append(root.routes, Route{
			method: route.method,
			path:   fullRoutePath,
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

	// prevent adding middlewares to parent after grouping
	r.sealed = true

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
	if r.sealed {
		panic("trail: cannot add middleware after handler, group, bind, or mount is added")
	}

	if len(middlewares) == 0 {
		return r
	}

	r.middlewares = append(r.middlewares, filterMiddlewares(middlewares)...)
	return r
}

// Routes returns all registered routes in the router.
func (r *Router) Routes() []Route {
	all := r.root().routes
	if r.prefix == "" {
		return all
	}

	var out []Route
	for _, route := range all {
		if route.path == r.prefix || strings.HasPrefix(route.path, r.prefix+"/") {
			out = append(out, route)
		}
	}
	return out
}

// Handle registers the handler for the given pattern.
func (r *Router) Handle(pattern string, handler http.Handler) {
	if pattern == "" || handler == nil {
		return
	}

	// parse method and path from pattern
	method, path := parsePattern(pattern)

	// register the route
	r.addRoute(method, path, handler.ServeHTTP)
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

// ServeHTTP implements the http.Handler interface, allowing the router to serve HTTP requests.
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.mux.ServeHTTP(w, req)
}

func parsePattern(pattern string) (method, path string) {
	parts := strings.SplitN(pattern, " ", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return "", parts[0]
}

func (r *Router) addRoute(
	method,
	path string,
	handler http.HandlerFunc,
	middlewares ...func(http.Handler) http.Handler,
) {
	if handler == nil {
		return
	}

	// prevent adding middlewares to parent after grouping
	r.sealed = true

	// build the full path
	routePath := fullPath(
		r.prefix,
		normalizePath(r.prefix, path),
	)

	// build the pattern for registration
	pattern := routePath
	if method != "" {
		pattern = method + " " + routePath
	}

	if strings.HasSuffix(routePath, "/") {
		pattern += "{$}" // special marker to indicate trailing slash for exact match
	} else {
		pattern = strings.TrimRight(pattern, "/")
	}

	root := r.root()

	// add the route to the root router's route list for tracking
	trackedMethod := method
	if trackedMethod == "" {
		trackedMethod = "*"
	}

	// check for duplicate routes in the router
	for _, existing := range root.routes {
		if existing.method == trackedMethod && existing.path == routePath {
			panic("trail: route already exists: " + pattern)
		}
	}

	root.routes = append(root.routes, Route{
		method: trackedMethod,
		path:   routePath,
	})

	// register the handler with the root ServeMux, applying middlewares
	root.mux.HandleFunc(
		pattern,
		chain(handler, filterMiddlewares(slices.Concat(r.middlewares, middlewares))...).ServeHTTP,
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
		root.mux.Handle("/", chain(handler, middlewares...))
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
	root.mux.Handle(prefix, handler)

	// also register without trailing slash for exact matches
	// redirect to the version with trailing slash
	// to ensure consistent URL structure
	if pattern != "" && pattern != "/" {
		root.mux.Handle(pattern, http.RedirectHandler(prefix, http.StatusPermanentRedirect))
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

// cleanPrefix normalizes the prefix by ensuring it starts with a slash
// and does not end with a slash (unless it's the root).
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

// OPTIONS adds an OPTIONS route to the router.
func (r *Router) OPTIONS(
	path string,
	handler http.HandlerFunc,
	middlewares ...func(http.Handler) http.Handler,
) *Router {
	r.addRoute(http.MethodOptions, path, handler, middlewares...)
	return r
}

// HEAD adds a HEAD route to the router.
func (r *Router) HEAD(path string, handler http.HandlerFunc, middlewares ...func(http.Handler) http.Handler) *Router {
	r.addRoute(http.MethodHead, path, handler, middlewares...)
	return r
}

// CONNECT adds a CONNECT route to the router.
func (r *Router) CONNECT(
	path string,
	handler http.HandlerFunc,
	middlewares ...func(http.Handler) http.Handler,
) *Router {
	r.addRoute(http.MethodConnect, path, handler, middlewares...)
	return r
}

// TRACE adds a TRACE route to the router.
func (r *Router) TRACE(path string, handler http.HandlerFunc, middlewares ...func(http.Handler) http.Handler) *Router {
	r.addRoute(http.MethodTrace, path, handler, middlewares...)
	return r
}
