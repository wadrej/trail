# trail

**Trail** - idiomatic, zero-dependency HTTP router built on Go 1.22+ standard library.
No reflection, no magic - just clean routing on top of `net/http`.

> Trail keeps you on the standard path.

## Features

- Built on the Go 1.22 `ServeMux`; no third-party core dependency.
- Straightforward API: verb helpers, route builders, and groups.
- Flexible middleware chaining at router, group, and route level.
- Easy composition with `Group`, `Bind`, and `Mount`.
- Path normalisation to avoid duplicate handler registration.
- Tiny and readable codebase that embraces Go’s standard patterns.

## Installation

```bash
go get github.com/wadrej/trail
```

Go ≥ 1.22 is required because Trail relies on the new `ServeMux` path features.

## Quick Start

```go
package main

import (
	"net/http"
	"github.com/wadrej/trail"
)

func main() {
	r := trail.New()

	r.GET("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	r.GET("/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		w.Write([]byte("user: " + id))
	})

	http.ListenAndServe(":8080", r)
}

```

## API Overview

| Helper                            | Purpose                                                                 |
| --------------------------------- | ----------------------------------------------------------------------- |
| `trail.New()`                     | Construct a new router (`*trail.Router`).                               |
| `(*Router).Use(mw ...)`           | Add middleware at the current scope (router/group).                     |
| `(*Router).Group(prefix, mw ...)` | Create a scoped router inheriting parent middleware and prefix.         |
| `(*Router).GET/POST/...`          | Register handlers for common HTTP verbs.                                |
| `(*Router).Route(method, path)`   | Build a route with chained configuration; returns `*RouteBuilder`.      |
| `(*RouteBuilder).With(mw ...)`    | Attach extra middleware to the specific route.                          |
| `(*RouteBuilder).Handler(fn)`     | Finalise the route with a handler.                                      |
| `(*Router).Bind(prefix, child)`   | Mount another Trail router under a prefix while keeping route metadata. |
| `(*Router).Mount(prefix, h, mw)`  | Mount any `http.Handler`, optionally wrapping with middleware.          |
| `(*Router).Handle/HandleFunc`     | Register handlers using `ServeMux`-style patterns (`METHOD path`).      |
| `(*Router).Routes()`              | Inspect registered routes (for tests, docs, etc.).                      |

## Philosophy

Trail follows Go’s design values:

- Lean on the standard library.
- Prefer explicit, readable code to clever abstractions.
- Keep the surface area small and predictable.

## License

MIT © 2025 wadrej
