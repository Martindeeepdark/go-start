package response

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type coded struct {
	code      int32
	stability bool
}

func (e coded) Error() string           { return "secret db details" }
func (e coded) Code() int32             { return e.code }
func (e coded) Msg() string             { return "public message" }
func (e coded) IsAffectStability() bool { return e.stability }

func verify(t *testing.T, w *httptest.ResponseRecorder, status, code int) Response {
	t.Helper()
	var body Response
	raw := w.Body.String()
	if err := json.Unmarshal([]byte(raw), &body); err != nil || w.Code != status || body.Code != code || body.TraceID == "" || body.TraceID != w.Header().Get("X-Trace-ID") || !strings.Contains(raw, `"data":`) || strings.Contains(raw, "secret") || body.Message == "" || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("want HTTP %d / code %d, got %d %s", status, code, w.Code, raw)
	}
	return body
}

func TestBusinessAndServerErrors(t *testing.T) {
	for _, tc := range []struct {
		err          error
		status, code int
	}{
		{nil, 200, 0},
		{fmt.Errorf("private: %w", coded{1001002, false}), 200, 1001002},
		{coded{1001002, true}, 500, 20001},
		{coded{0, false}, 500, 20001},
		{errors.New("secret"), 500, 20001},
		{coded{20002, true}, 503, 20002},
		{coded{10002, false}, 401, 10002},
	} {
		w := httptest.NewRecorder()
		Write(w, httptest.NewRequest("GET", "/", nil), "value", tc.err)
		b := verify(t, w, tc.status, tc.code)
		if tc.err != nil && b.Data != nil {
			t.Fatal("leaked partial data")
		}
		if tc.code == 1001002 && b.Message != "public message" {
			t.Fatal(b)
		}
	}
	w := httptest.NewRecorder()
	Write(w, httptest.NewRequest("GET", "/", nil), make(chan int), nil)
	verify(t, w, 500, 20001)
}

func TestGinCodes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct{ input, status, code int }{
		{1001002, 200, 1001002}, {10001, 200, 10001}, {400, 200, 10001}, {CodeNotFound, 200, 10005},
		{401, 401, 10002}, {403, 403, 10003}, {429, 429, 10004}, {500, 500, 20001}, {503, 503, 20002},
		{CodeUnauthorized, 401, 10002}, {CodeForbidden, 403, 10003}, {CodeRateLimited, 429, 10004},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/", nil)
		c.Set("trace_id", "from-middleware")
		msg := "public"
		if tc.status >= 500 {
			msg = "secret"
		}
		Error(c, tc.input, msg)
		b := verify(t, w, tc.status, tc.code)
		if b.TraceID != "from-middleware" {
			t.Fatal(b)
		}
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/", nil)
	ErrorWithData(c, 1001002, "订单已发货", "order-42")
	if b := verify(t, w, 200, 1001002); b.Data != "order-42" {
		t.Fatal(b)
	}
}

func TestTransportErrors(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) { Write(w, r, r.PathValue("id"), nil) })
	g := gin.New()
	RegisterHTTPFailures(g)
	g.GET("/orders/:id", func(c *gin.Context) { Success(c, c.Param("id")) })
	for _, h := range []http.Handler{Routes(mux), g} {
		for _, tc := range []struct {
			method, path string
			status, code int
		}{
			{"GET", "/orders/42", 200, 0}, {"POST", "/orders/42", 405, 10008},
		} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			b := verify(t, w, tc.status, tc.code)
			if tc.status == 200 && b.Data != "42" {
				t.Fatal("lost path variable")
			}
		}
	}
}

func TestObserver(t *testing.T) {
	var results []Outcome
	r := httptest.NewRequest("GET", "/", nil)
	r = r.WithContext(WithObserver(r.Context(), func(o Outcome) { results = append(results, o) }))
	for _, err := range []error{coded{1001001, false}, errors.New("secret")} {
		Write(httptest.NewRecorder(), r, nil, err)
	}
	if len(results) != 2 || results[0].AffectsStability || !results[1].AffectsStability || results[0].Code != 1001001 || results[1].TraceID == "" {
		t.Fatal(results)
	}
}

func TestRouteMissKeepsNative404(t *testing.T) {
	mux := http.NewServeMux()
	g := gin.New()
	RegisterHTTPFailures(g)
	for _, pair := range []struct {
		name         string
		raw, wrapped http.Handler
	}{
		{"ServeMux", mux, Routes(mux)}, {"Gin", gin.New(), g},
	} {
		t.Run(pair.name, func(t *testing.T) {
			for _, method := range []string{"GET", "POST", "HEAD"} {
				req := httptest.NewRequest(method, "/absent", nil)
				req = req.WithContext(WithObserver(req.Context(), func(Outcome) { t.Fatal("404 entered business observer") }))
				want, got := httptest.NewRecorder(), httptest.NewRecorder()
				pair.raw.ServeHTTP(want, req.Clone(req.Context()))
				pair.wrapped.ServeHTTP(got, req)
				if got.Code != http.StatusNotFound || got.Body.String() != want.Body.String() || got.Header().Get("Content-Type") != want.Header().Get("Content-Type") || got.Header().Get("X-Trace-ID") != "" {
					t.Errorf("%s got %d %v %q, expected native 404 %v %q", method, got.Code, got.Header(), got.Body, want.Header(), want.Body)
				}
			}
		})
	}
}

func TestGinPreservesExistingNoRoute(t *testing.T) {
	router := gin.New()
	router.NoRoute(func(c *gin.Context) { c.Status(http.StatusNotFound); c.Writer.WriteHeaderNow() })
	RegisterHTTPFailures(router)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/absent", nil))
	if w.Code != 404 || w.Body.Len() != 0 {
		t.Fatal(w.Code, w.Body)
	}
}

func TestExplicitHTTP404HasNoEnvelope(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/absent", nil)
	Error(c, http.StatusNotFound, "private")
	if w.Code != 404 || json.Valid(w.Body.Bytes()) || strings.Contains(w.Body.String(), "private") {
		t.Fatal(w.Code, w.Body)
	}
}
