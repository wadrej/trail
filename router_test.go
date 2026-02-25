package trail_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/wadrej/trail"
)

// base tests

func TestRouterHandlesStandardMethods(t *testing.T) {
	type registerFn func(*trail.Router, string, http.HandlerFunc, ...func(http.Handler) http.Handler) *trail.Router

	cases := []struct {
		name       string
		method     string
		register   registerFn
		path       string
		statusCode int
	}{
		{"GET", http.MethodGet, (*trail.Router).GET, "/get", http.StatusOK},
		{"POST", http.MethodPost, (*trail.Router).POST, "/post", http.StatusCreated},
		{"PUT", http.MethodPut, (*trail.Router).PUT, "/put", http.StatusAccepted},
		{"PATCH", http.MethodPatch, (*trail.Router).PATCH, "/patch", http.StatusNoContent},
		{"DELETE", http.MethodDelete, (*trail.Router).DELETE, "/delete", http.StatusNoContent},
		{"OPTIONS", http.MethodOptions, (*trail.Router).OPTIONS, "/options", http.StatusOK},
		{"HEAD", http.MethodHead, (*trail.Router).HEAD, "/head", http.StatusOK},
		{"CONNECT", http.MethodConnect, (*trail.Router).CONNECT, "/connect", http.StatusOK},
		{"TRACE", http.MethodTrace, (*trail.Router).TRACE, "/trace", http.StatusOK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			router := trail.New()
			tc.register(router, tc.path, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.statusCode)
			})

			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, httptest.NewRequest(tc.method, tc.path, http.NoBody))

			assert.Equal(t, tc.statusCode, rr.Code)
			assert.Len(t, router.Routes(), 1)
			assert.Equal(t, tc.method+" "+tc.path, router.Routes()[0].String())
		})
	}
}

func TestRouterDuplicateRoutePanics(t *testing.T) {
	t.Run("verb route", func(t *testing.T) {
		router := trail.New()
		router.GET("/duplicate", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		assert.Panics(t, func() {
			router.GET("/duplicate", func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			})
		})
	})

	t.Run("Handle", func(t *testing.T) {
		router := trail.New()
		router.Handle("/dup", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		assert.Panics(t, func() {
			router.Handle("/dup", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		})
	})

	t.Run("HandleFunc", func(t *testing.T) {
		router := trail.New()
		router.HandleFunc("/dup", func(http.ResponseWriter, *http.Request) {})
		assert.Panics(t, func() {
			router.HandleFunc("/dup", func(http.ResponseWriter, *http.Request) {})
		})
	})
}

func TestRouterSealedPanics(t *testing.T) {
	t.Run("Use after route", func(t *testing.T) {
		router := trail.New()
		router.GET("/foo", func(http.ResponseWriter, *http.Request) {})
		assert.Panics(t, func() { router.Use(testMiddleware) })
	})

	t.Run("Use after Group", func(t *testing.T) {
		router := trail.New()
		router.Group("/api")
		assert.Panics(t, func() { router.Use(testMiddleware) })
	})

	t.Run("Use after Bind", func(t *testing.T) {
		router := trail.New()
		router.Bind("/api", trail.New())
		assert.Panics(t, func() { router.Use(testMiddleware) })
	})

	t.Run("Use after Mount", func(t *testing.T) {
		router := trail.New()
		router.Mount("/api", http.NewServeMux())
		assert.Panics(t, func() { router.Use(testMiddleware) })
	})
}

func TestRouterGroupAndMounting(t *testing.T) {
	t.Run("group", func(t *testing.T) {
		log, buf := testLogger()
		router := trail.New()
		router.Use(loggerMiddleware(log))

		api := router.Group("/api/v1")
		api.GET("/get", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/v1/get", http.NoBody))

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, buf.String(), "method=GET path=/api/v1/get status=200")
		assert.Len(t, router.Routes(), 1)
		assert.Equal(t, "GET /api/v1/get", router.Routes()[0].String())
	})

	t.Run("nested groups", func(t *testing.T) {
		log, buf := testLogger()
		router := trail.New()
		router.Use(loggerMiddleware(log))

		api := router.Group("/api", testMiddleware)
		v1 := api.Group("/v1", testMiddleware)
		v1.GET("/get", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}, testMiddleware)

		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/v1/get", http.NoBody))

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Equal(t, "true", rr.Header().Get("X-Test-Middleware"))
		assert.Contains(t, buf.String(), "method=GET path=/api/v1/get status=200")
		assert.Len(t, router.Routes(), 1)
		assert.Equal(t, "GET /api/v1/get", router.Routes()[0].String())
	})

	t.Run("bind", func(t *testing.T) {
		log, buf := testLogger()
		router := trail.New()
		router.Use(loggerMiddleware(log))

		api := trail.New()
		api.GET("/get", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		router.Bind("/api/v1", api)

		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/v1/get", http.NoBody))

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, buf.String(), "method=GET path=/api/v1/get status=200")
		assert.Len(t, router.Routes(), 1)
		assert.Equal(t, "GET /api/v1/get", router.Routes()[0].String())
	})

	t.Run("mount", func(t *testing.T) {
		log, buf := testLogger()
		router := trail.New()
		router.Use(loggerMiddleware(log))

		api := http.NewServeMux()
		api.HandleFunc("/get", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		router.Mount("/api/v1", api, testMiddleware)

		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/v1/get", http.NoBody))

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Equal(t, "true", rr.Header().Get("X-Test-Middleware"))
		assert.Contains(t, buf.String(), "method=GET path=/api/v1/get status=200")
		assert.Len(t, router.Routes(), 1)
		assert.Equal(t, "* /api/v1", router.Routes()[0].String())
	})

	t.Run("mount redirect without trailing slash", func(t *testing.T) {
		router := trail.New()
		router.Mount("/api", http.NewServeMux())

		// POST confirms 308 (not 301): the method is preserved on redirect.
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api", http.NoBody))

		assert.Equal(t, http.StatusPermanentRedirect, rr.Code)
		assert.Equal(t, "/api/", rr.Header().Get("Location"))
	})

	t.Run("mount at root", func(t *testing.T) {
		log, buf := testLogger()
		router := trail.New()
		router.Use(loggerMiddleware(log))

		api := http.NewServeMux()
		api.HandleFunc("/get", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		router.Mount("/", api, testMiddleware)

		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/get", http.NoBody))

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Equal(t, "true", rr.Header().Get("X-Test-Middleware"))
		assert.Contains(t, buf.String(), "method=GET path=/get status=200")
		assert.Len(t, router.Routes(), 1)
		assert.Equal(t, "* /", router.Routes()[0].String())
	})
}

func TestRouterPathNormalization(t *testing.T) {
	t.Run("trailing slash in route, no slash in request", func(t *testing.T) {
		router := trail.New()
		router.GET("/get/", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/get", http.NoBody))

		// ServeMux redirects to the trailing-slash URL; exact code (301 vs 307) varies by Go version.
		assert.True(t, rr.Code == http.StatusMovedPermanently || rr.Code == http.StatusTemporaryRedirect)
		assert.Equal(t, "/get/", rr.Header().Get("Location"))
	})

	cases := []struct {
		name        string
		setup       func(*trail.Router)
		requestPath string
		wantCode    int
	}{
		{
			name: "trailing slash",
			setup: func(r *trail.Router) {
				r.GET("/trailing/", func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusOK)
				})
			},
			requestPath: "/trailing/",
			wantCode:    http.StatusOK,
		},
		{
			name: "root path",
			setup: func(r *trail.Router) {
				r.GET("/", func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusOK)
				})
			},
			requestPath: "/",
			wantCode:    http.StatusOK,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := trail.New()
			tc.setup(router)

			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.requestPath, http.NoBody))

			assert.Equal(t, tc.wantCode, rr.Code)
		})
	}
}

func TestRouterNilHandlerAndEmptyPath(t *testing.T) {
	router := trail.New()

	router.GET("/not-exists", nil)
	router.GET("", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/not-exists", http.NoBody))

	assert.Equal(t, http.StatusNotFound, rr.Code)
	assert.Len(t, router.Routes(), 1)
}

func TestRouterHandleVariants(t *testing.T) {
	cases := []struct {
		name      string
		setup     func(*trail.Router)
		request   *http.Request
		wantRoute string
		wantCode  int
	}{
		{
			name: "Handle",
			setup: func(r *trail.Router) {
				r.Handle("/handle", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusOK)
				}))
			},
			request:   httptest.NewRequest(http.MethodGet, "/handle", http.NoBody),
			wantRoute: "* /handle",
			wantCode:  http.StatusOK,
		},
		{
			name: "HandleFunc",
			setup: func(r *trail.Router) {
				r.HandleFunc("/handlefunc", func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusCreated)
				})
			},
			request:   httptest.NewRequest(http.MethodGet, "/handlefunc", http.NoBody),
			wantRoute: "* /handlefunc",
			wantCode:  http.StatusCreated,
		},
		{
			name: "Handle POST",
			setup: func(r *trail.Router) {
				r.Handle("POST /posthandle", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusAccepted)
				}))
			},
			request:   httptest.NewRequest(http.MethodPost, "/posthandle", http.NoBody),
			wantRoute: "POST /posthandle",
			wantCode:  http.StatusAccepted,
		},
		{
			name: "HandleFunc POST",
			setup: func(r *trail.Router) {
				r.HandleFunc("POST /posthandlefunc", func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusAccepted)
				})
			},
			request:   httptest.NewRequest(http.MethodPost, "/posthandlefunc", http.NoBody),
			wantRoute: "POST /posthandlefunc",
			wantCode:  http.StatusAccepted,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := trail.New()
			tc.setup(router)

			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, tc.request)

			assert.Equal(t, tc.wantCode, rr.Code)
			routes := router.Routes()
			assert.Len(t, routes, 1)
			assert.Equal(t, tc.wantRoute, routes[0].String())
		})
	}
}

func TestRouterGroupPrefixBoundary(t *testing.T) {
	router := trail.New()

	group := router.Group("/in")
	group.GET("/index", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	group.GET("/inbound", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	for _, path := range []string{"/in/index", "/in/inbound"} {
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, http.NoBody))
		assert.Equal(t, http.StatusOK, rr.Code, path)
	}

	routes := router.Routes()
	assert.Len(t, routes, 2)
	assert.Equal(t, "GET /in/index", routes[0].String())
	assert.Equal(t, "GET /in/inbound", routes[1].String())
}

func TestRouterPathVariables(t *testing.T) {
	cases := []struct {
		name        string
		setup       func(*trail.Router, *string)
		requestPath string
		wantID      string
		wantRoute   string
	}{
		{
			name: "root",
			setup: func(r *trail.Router, captured *string) {
				r.GET("/users/{id}", func(w http.ResponseWriter, req *http.Request) {
					*captured = req.PathValue("id")
					w.WriteHeader(http.StatusOK)
				})
			},
			requestPath: "/users/42",
			wantID:      "42",
			wantRoute:   "GET /users/{id}",
		},
		{
			name: "group",
			setup: func(r *trail.Router, captured *string) {
				api := r.Group("/api")
				api.GET("/users/{id}", func(w http.ResponseWriter, req *http.Request) {
					*captured = req.PathValue("id")
					w.WriteHeader(http.StatusOK)
				})
			},
			requestPath: "/api/users/7",
			wantID:      "7",
			wantRoute:   "GET /api/users/{id}",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := trail.New()
			var captured string

			tc.setup(router, &captured)

			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.requestPath, http.NoBody))

			assert.Equal(t, http.StatusOK, rr.Code)
			assert.Equal(t, tc.wantID, captured)

			routes := router.Routes()
			if assert.Len(t, routes, 1) {
				assert.Equal(t, tc.wantRoute, routes[0].String())
			}
		})
	}
}

func TestRouterBindMountGuards(t *testing.T) {
	t.Run("bind nil router", func(t *testing.T) {
		router := trail.New()
		assert.Same(t, router, router.Bind("/api", nil))
		assert.Empty(t, router.Routes())
	})

	t.Run("mount nil handler", func(t *testing.T) {
		router := trail.New()
		assert.Same(t, router, router.Mount("/api", nil))
		assert.Empty(t, router.Routes())
	})
}

func TestRouterHandleGuardClauses(t *testing.T) {
	router := trail.New()

	router.Handle("", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	router.Handle("/path", nil)

	router.HandleFunc("", func(http.ResponseWriter, *http.Request) {})
	router.HandleFunc("/func", nil)

	assert.Empty(t, router.Routes())
}

func TestRouteAccessors(t *testing.T) {
	router := trail.New()
	router.GET("/users", func(http.ResponseWriter, *http.Request) {})
	router.Handle("/catch-all", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	routes := router.Routes()
	if assert.Len(t, routes, 2) {
		assert.Equal(t, "GET", routes[0].Method())
		assert.Equal(t, "/users", routes[0].Path())
		assert.Equal(t, "*", routes[1].Method())
		assert.Equal(t, "/catch-all", routes[1].Path())
	}
}

func TestRouterGroupRoutes(t *testing.T) {
	router := trail.New()
	api := router.Group("/api")
	api.GET("/users", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	api.POST("/users", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) })
	router.GET("/health", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

	apiRoutes := api.Routes()
	assert.Len(t, apiRoutes, 2)
	routeStrs := make([]string, len(apiRoutes))
	for i, route := range apiRoutes {
		routeStrs[i] = route.String()
	}
	assert.ElementsMatch(t, []string{"GET /api/users", "POST /api/users"}, routeStrs)
	assert.Len(t, router.Routes(), 3)
}

func TestRouterUseNoArgs(t *testing.T) {
	router := trail.New()
	result := router.Use()
	assert.Same(t, router, result)
	assert.Empty(t, router.Routes())
}

func TestRouterBindEdgeCases(t *testing.T) {
	t.Run("bind at root (empty prefix)", func(t *testing.T) {
		api := trail.New()
		api.GET("/users", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		router := trail.New()
		router.Bind("", api)

		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/users", http.NoBody))
		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Len(t, router.Routes(), 1)
	})

	t.Run("bind sub-group panics", func(t *testing.T) {
		base := trail.New()
		sub := base.Group("/v1")
		sub.GET("/users", func(w http.ResponseWriter, r *http.Request) {})
		router := trail.New()
		assert.Panics(t, func() {
			router.Bind("/api", sub)
		})
	})

	t.Run("duplicate route panics", func(t *testing.T) {
		api1 := trail.New()
		api1.GET("/users", func(w http.ResponseWriter, r *http.Request) {})
		router := trail.New()
		router.Bind("/api", api1)

		api2 := trail.New()
		api2.GET("/users", func(w http.ResponseWriter, r *http.Request) {})
		assert.Panics(t, func() {
			router.Bind("/api", api2)
		})
	})
}

func TestRouterPathNormalizationEdgeCases(t *testing.T) {
	cases := []struct {
		name        string
		setup       func(*trail.Router)
		requestPath string
		wantCode    int
	}{
		{
			name: "path without leading slash",
			setup: func(r *trail.Router) {
				r.GET("noSlash", func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusOK)
				})
			},
			requestPath: "/noSlash",
			wantCode:    http.StatusOK,
		},
		{
			name: "group prefix without leading slash",
			setup: func(r *trail.Router) {
				g := r.Group("api")
				g.GET("/users", func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusOK)
				})
			},
			requestPath: "/api/users",
			wantCode:    http.StatusOK,
		},
		{
			name: "path equals group prefix",
			setup: func(r *trail.Router) {
				g := r.Group("/api")
				g.GET("/api", func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusOK)
				})
			},
			requestPath: "/api/",
			wantCode:    http.StatusOK,
		},
		{
			name: "absolute path includes group prefix",
			setup: func(r *trail.Router) {
				g := r.Group("/api")
				g.GET("/api/users", func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusOK)
				})
			},
			requestPath: "/api/users",
			wantCode:    http.StatusOK,
		},
		{
			name: "empty child group prefix",
			setup: func(r *trail.Router) {
				g := r.Group("/api")
				sub := g.Group("")
				sub.GET("/users", func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusOK)
				})
			},
			requestPath: "/api/users",
			wantCode:    http.StatusOK,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := trail.New()
			tc.setup(router)

			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.requestPath, http.NoBody))

			assert.Equal(t, tc.wantCode, rr.Code)
		})
	}
}

// middleware tests
func TestRouterMiddlewareUsage(t *testing.T) {
	t.Run("router-level middleware", func(t *testing.T) {
		router := trail.New()
		router.Use(testMiddleware)

		router.GET("/get", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/get", http.NoBody))

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Equal(t, "true", rr.Header().Get("X-Test-Middleware"))
	})

	t.Run("route-level middleware", func(t *testing.T) {
		router := trail.New()

		router.GET("/get", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}, testMiddleware)

		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/get", http.NoBody))

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Equal(t, "true", rr.Header().Get("X-Test-Middleware"))
	})

	t.Run("nil middleware ignored", func(t *testing.T) {
		router := trail.New()

		router.Use(nil, nil)
		router.GET("/get", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}, nil)

		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/get", http.NoBody))

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Empty(t, rr.Header().Get("X-Test-Middleware"))
	})
}

func TestRouterMiddlewareOrder(t *testing.T) {
	var order []string

	mw1 := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "mw1-before")
			next.ServeHTTP(w, r)
			order = append(order, "mw1-after")
		})
	}

	mw2 := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "mw2-before")
			next.ServeHTTP(w, r)
			order = append(order, "mw2-after")
		})
	}

	router := trail.New()
	router.Use(mw1)

	router.GET("/test", func(w http.ResponseWriter, r *http.Request) {
		order = append(order, "handler")
		w.WriteHeader(http.StatusOK)
	}, mw2)

	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/test", http.NoBody))

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, []string{"mw1-before", "mw2-before", "handler", "mw2-after", "mw1-after"}, order)
}

// helpers
var testMiddleware = func(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Test-Middleware", "true")
		next.ServeHTTP(w, r)
	})
}

func loggerMiddleware(logger *slog.Logger) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rw := wrapResponseWriter(w)

			next.ServeHTTP(rw, r)

			status := rw.statusCode
			if status == 0 {
				status = http.StatusOK
			}

			logger.Info(
				"request received",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", status),
			)
		})
	}
}

func testLogger() (*slog.Logger, *bytes.Buffer) {
	buf := new(bytes.Buffer)
	return slog.New(slog.NewTextHandler(buf, nil)), buf
}

type responseWriterWrapper struct {
	http.ResponseWriter
	statusCode    int
	headerWritten bool
}

func wrapResponseWriter(w http.ResponseWriter) *responseWriterWrapper {
	return &responseWriterWrapper{ResponseWriter: w}
}

func (rw *responseWriterWrapper) WriteHeader(statusCode int) {
	if rw.headerWritten {
		return
	}

	rw.ResponseWriter.WriteHeader(statusCode)
	rw.statusCode = statusCode
	rw.headerWritten = true
}

func (rw *responseWriterWrapper) Write(b []byte) (int, error) {
	if !rw.headerWritten {
		rw.WriteHeader(http.StatusOK)
	}

	return rw.ResponseWriter.Write(b)
}

func (rw *responseWriterWrapper) Unwrap() http.ResponseWriter {
	return rw.ResponseWriter
}
