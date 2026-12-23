package main

import (
	"example.org/shop/internal/model"
	"example.org/shop/internal/repository"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGroupGuard(t *testing.T) {
	repo := repository.NewMemory()
	u := model.User{Username: "alex", Email: "old@example.org", Status: model.UserActive}
	if err := repo.User.Create(t.Context(), &u); err != nil {
		t.Fatal(err)
	}
	app := newRouter(repo)
	for _, action := range []string{"detail", "disable"} {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/users/"+action, strings.NewReader(`{"id":1}`)))
		if w.Code != 403 {
			t.Fatalf("%s bypassed group guard: %d", action, w.Code)
		}
	}
	after, err := repo.User.FindByID(t.Context(), u.ID)
	if err != nil || after.Status != model.UserActive {
		t.Fatal(after, err)
	}
}
