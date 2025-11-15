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

func TestRouterRouteBuilder(t *testing.T) {
	log, buf := testLogger()
	router := trail.New()
	router.Use(loggerMiddleware(log))

	router.Route(http.MethodGet, "/get").
		With(testMiddleware).
		Handler(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

	group := router.Group("/api/v1")
	group.Route(http.MethodGet, "/get").
		With(testMiddleware).
		Handler(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/get", http.NoBody))

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "true", rr.Header().Get("X-Test-Middleware"))
	assert.Contains(t, buf.String(), "method=GET path=/get status=200")

	rrGroup := httptest.NewRecorder()
	router.ServeHTTP(rrGroup, httptest.NewRequest(http.MethodGet, "/api/v1/get", http.NoBody))

	assert.Equal(t, http.StatusOK, rrGroup.Code)
	assert.Equal(t, "true", rrGroup.Header().Get("X-Test-Middleware"))
	assert.Contains(t, buf.String(), "method=GET path=/api/v1/get status=200")

	routes := router.Routes()
	assert.Len(t, routes, 2)
	assert.Equal(t, "GET /get", routes[0].String())
	assert.Equal(t, "GET /api/v1/get", routes[1].String())
}

func TestRouterPathNormalization(t *testing.T) {
	cases := []struct {
		name        string
		setup       func(*trail.Router)
		requestPath string
		wantCode    int
	}{
		{
			name: "trailing slash in route, no slash in request",
			setup: func(r *trail.Router) {
				r.GET("/get/", func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusOK)
				})
			},
			requestPath: "/get",
			wantCode:    http.StatusMovedPermanently,
		},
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

func TestRouterErrorHandling(t *testing.T) {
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
			wantRoute: "GET /handle",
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
			wantRoute: "GET /handlefunc",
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

func TestRouteBuilderGuardClauses(t *testing.T) {
	cases := []struct {
		name     string
		register func(*trail.Router)
	}{
		{
			name: "nil handler",
			register: func(r *trail.Router) {
				r.Route(http.MethodGet, "/nil").Handler(nil)
			},
		},
		{
			name: "empty method",
			register: func(r *trail.Router) {
				r.Route("", "/missing-method").Handler(func(http.ResponseWriter, *http.Request) {})
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := trail.New()
			tc.register(router)
			assert.Empty(t, router.Routes(), "guard clause should prevent route registration")
		})
	}
}

func TestRouteBuilderAllowsRootPath(t *testing.T) {
	router := trail.New()
	router.Route(http.MethodGet, "").Handler(func(http.ResponseWriter, *http.Request) {})

	assert.Len(t, router.Routes(), 1)
	assert.Equal(t, "GET /", router.Routes()[0].String())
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

func TestRouterUseNoopWithEmptyInput(t *testing.T) {
	router := trail.New()
	assert.Same(t, router, router.Use())
	assert.Same(t, router, router.Use())
	router.Route(http.MethodGet, "/check").Handler(func(http.ResponseWriter, *http.Request) {})

	assert.Len(t, router.Routes(), 1)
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
	assert.Equal(t, []string{"mw2-before", "mw1-before", "handler", "mw1-after", "mw2-after"}, order)
}

func TestRouteBuilderMiddleware(t *testing.T) {
	t.Run("inherits parent middleware", func(t *testing.T) {
		var middlewareExecuted bool
		var handlerExecuted bool

		parentMiddleware := func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				middlewareExecuted = true
				w.Header().Set("X-Parent-Middleware", "executed")
				next.ServeHTTP(w, r)
			})
		}

		router := trail.New()
		group := router.Group("/api", parentMiddleware)

		group.Route(http.MethodGet, "/test").Handler(func(w http.ResponseWriter, r *http.Request) {
			handlerExecuted = true
			w.WriteHeader(http.StatusOK)
		})

		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/test", http.NoBody))

		assert.True(t, middlewareExecuted, "expected parent group middleware to execute")
		assert.True(t, handlerExecuted, "expected handler to execute")
		assert.Equal(t, "executed", rr.Header().Get("X-Parent-Middleware"))
		assert.Equal(t, http.StatusOK, rr.Code)
	})

	t.Run("inherits nested middleware", func(t *testing.T) {
		var rootExecuted bool
		var groupExecuted bool
		var nestedExecuted bool

		rootMiddleware := func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				rootExecuted = true
				w.Header().Set("X-Root-Middleware", "executed")
				next.ServeHTTP(w, r)
			})
		}

		groupMiddleware := func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				groupExecuted = true
				w.Header().Set("X-Group-Middleware", "executed")
				next.ServeHTTP(w, r)
			})
		}

		nestedMiddleware := func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nestedExecuted = true
				w.Header().Set("X-Nested-Middleware", "executed")
				next.ServeHTTP(w, r)
			})
		}

		router := trail.New()
		router.Use(rootMiddleware)

		api := router.Group("/api", groupMiddleware)
		v1 := api.Group("/v1", nestedMiddleware)

		v1.Route(http.MethodGet, "/users").Handler(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/v1/users", http.NoBody))

		assert.True(t, rootExecuted, "expected root middleware to execute")
		assert.True(t, groupExecuted, "expected group middleware to execute")
		assert.True(t, nestedExecuted, "expected nested middleware to execute")

		assert.Equal(t, "executed", rr.Header().Get("X-Root-Middleware"))
		assert.Equal(t, "executed", rr.Header().Get("X-Group-Middleware"))
		assert.Equal(t, "executed", rr.Header().Get("X-Nested-Middleware"))
		assert.Equal(t, http.StatusOK, rr.Code)
	})

	t.Run("combines additional middleware", func(t *testing.T) {
		var parentExecuted bool
		var routeExecuted bool

		parentMiddleware := func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				parentExecuted = true
				w.Header().Set("X-Parent", "executed")
				next.ServeHTTP(w, r)
			})
		}

		routeMiddleware := func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				routeExecuted = true
				w.Header().Set("X-Route", "executed")
				next.ServeHTTP(w, r)
			})
		}

		router := trail.New()
		group := router.Group("/api", parentMiddleware)

		group.Route(http.MethodPost, "/data").
			With(routeMiddleware).
			Handler(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusCreated)
			})

		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/data", http.NoBody))

		assert.True(t, parentExecuted, "expected parent middleware to execute")
		assert.True(t, routeExecuted, "expected route middleware to execute")
		assert.Equal(t, "executed", rr.Header().Get("X-Parent"))
		assert.Equal(t, "executed", rr.Header().Get("X-Route"))
		assert.Equal(t, http.StatusCreated, rr.Code)
	})

	t.Run("root middleware executes once", func(t *testing.T) {
		var hits int

		rootMiddleware := func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits++
				next.ServeHTTP(w, r)
			})
		}

		router := trail.New()
		router.Use(rootMiddleware)

		router.Route(http.MethodGet, "/dup").Handler(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/dup", http.NoBody))

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Equal(t, 1, hits)
	})
}

func TestMiddlewareDuplicationScenarios(t *testing.T) {
	t.Run("route builder executes once", func(t *testing.T) {
		var count int

		countingMiddleware := func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count++
				w.Header().Add("X-Execution-Count", "1")
				next.ServeHTTP(w, r)
			})
		}

		router := trail.New()
		group := router.Group("/api", countingMiddleware)

		group.Route(http.MethodGet, "/test").Handler(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/test", http.NoBody))

		assert.Equal(t, 1, count, "middleware should execute exactly once")
		assert.Len(t, rr.Header().Values("X-Execution-Count"), 1)
		assert.Equal(t, http.StatusOK, rr.Code)
	})

	t.Run("same middleware reused executes twice", func(t *testing.T) {
		var hits int

		mw := func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits++
				w.Header().Add("X-MW", "executed")
				next.ServeHTTP(w, r)
			})
		}

		router := trail.New()
		router.Use(mw)

		group := router.Group("/api", mw)
		group.Route(http.MethodGet, "/test").Handler(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/test", http.NoBody))

		assert.Equal(t, 2, hits)
		assert.Equal(t, http.StatusOK, rr.Code)
	})

	t.Run("route builder matches verb helpers", func(t *testing.T) {
		cases := []struct {
			name     string
			register func(*trail.Router, *trail.Router)
		}{
			{
				name: "route_builder",
				register: func(root *trail.Router, group *trail.Router) {
					group.Route(http.MethodGet, "/test").Handler(func(w http.ResponseWriter, r *http.Request) {
						w.WriteHeader(http.StatusOK)
					})
				},
			},
			{
				name: "verb_helper",
				register: func(root *trail.Router, group *trail.Router) {
					group.GET("/test", func(w http.ResponseWriter, r *http.Request) {
						w.WriteHeader(http.StatusOK)
					})
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				type counters struct {
					root  int
					group int
				}

				var c counters

				middleware := func(counter *int) func(http.Handler) http.Handler {
					return func(next http.Handler) http.Handler {
						return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
							*counter++
							next.ServeHTTP(w, r)
						})
					}
				}

				root := trail.New()
				root.Use(middleware(&c.root))
				group := root.Group("/api", middleware(&c.group))

				tc.register(root, group)

				rr := httptest.NewRecorder()
				root.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/test", http.NoBody))

				assert.Equal(t, http.StatusOK, rr.Code)
				assert.Equal(t, 1, c.root, "root middleware should execute once")
				assert.Equal(t, 1, c.group, "group middleware should execute once")
			})
		}
	})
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
	bytesWritten  int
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

	n, err := rw.ResponseWriter.Write(b)
	rw.bytesWritten += n

	return n, err
}

func (rw *responseWriterWrapper) Unwrap() http.ResponseWriter {
	return rw.ResponseWriter
}
