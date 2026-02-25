# trail

**Trail** - idiomatic, zero-dependency HTTP router built on Go 1.22+ standard library.
No reflection, no magic - just clean routing on top of `net/http`.

> Trail keeps you on the standard path.

## Features

- Built on the Go 1.22 `ServeMux`; no third-party core dependency.
- Straightforward API: verb helpers, groups, and flexible composition.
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
	"log"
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

	log.Fatal(http.ListenAndServe(":8080", r))
}

```

## Middleware Execution Order

Middleware runs from outermost to innermost at request time.
Router-level middleware executes first, then group-level, then route-level.

```go
router.Use(logging)                  // executes first (outermost)
group := router.Group("/api", auth)  // executes second
group.GET("/data", h, rateLimit)     // executes last (innermost)
// order on request: logging → auth → rateLimit → handler
```

## Philosophy

Trail follows Go’s design values:

- Lean on the standard library.
- Prefer explicit, readable code to clever abstractions.
- Keep the surface area small and predictable.

## License

MIT License - see [LICENSE](LICENSE) for details.
