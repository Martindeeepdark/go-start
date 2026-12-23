package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"example.org/shop/internal/repository"
)

func TestUsersDisableRoute(t *testing.T) {
	app := newRouter(repository.NewMemory())
	post := func(action, body string, wantCode, wantStatus int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/v1/users/"+action, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		app.ServeHTTP(w, req)
		var v struct {
			Code int
			Data struct {
				ID       int
				Username string `json:"username"`
				Email    string `json:"email"`
				Status   *int
			}
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil || v.Code != wantCode || wantCode == 0 && (v.Data.ID != 1 || v.Data.Username != "alex" || v.Data.Email != "alex@example.org" || v.Data.Status == nil || *v.Data.Status != wantStatus) {
			t.Fatalf("%s: %d %s", action, w.Code, w.Body.String())
		}
	}
	post("create", `{"username":"alex","email":"alex@example.org"}`, 0, 1)
	post("disable", `{}`, 10001, 0)
	post("disable", `{"id":0}`, 10001, 0)
	post("disable", `{"id":1}`, 0, 0)
	post("detail", `{"id":1}`, 0, 0)
	post("disable", `{"id":1}`, 0, 0)
	post("disable", `{"id":999}`, 10005, 0)
}
