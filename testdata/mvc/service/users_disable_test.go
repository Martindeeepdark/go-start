package service

import (
	"context"
	"errors"
	"example.org/shop/internal/dto"
	"example.org/shop/internal/model"
	"example.org/shop/internal/repository"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"os"
	"sync"
	"testing"
)

// Only run database variants against disposable CI service containers.
func TestDisableKeepsConcurrentEdits(t *testing.T) {
	t.Run("memory", func(t *testing.T) { exerciseDisable(t, repository.NewMemory().User) })
	for _, engine := range []string{"mysql", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			if os.Getenv("GO_START_EPHEMERAL_DB") != "1" {
				t.Skip("CI databases disabled")
			}
			var driver gorm.Dialector = mysql.Open("demo:demo@tcp(127.0.0.1:13306)/demo?parseTime=true")
			if engine == "postgres" {
				driver = postgres.Open("host=127.0.0.1 port=15432 dbname=demo user=demo password=demo sslmode=disable")
			}
			db, err := gorm.Open(driver, &gorm.Config{TranslateError: true})
			if err != nil {
				t.Fatal(err)
			}
			sql, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			defer sql.Close()
			if err = db.AutoMigrate(&model.User{}); err != nil {
				t.Fatal(err)
			}
			exerciseDisable(t, repository.NewUserRepository(db))
		})
	}
}

// The old read/edit/save path fails here deterministically. A status
// change must never issue a separate profile lookup before writing.
type noPreRead struct{ repository.UserRepository }

func (noPreRead) FindByID(context.Context, uint) (*model.User, error) {
	return nil, errors.New("unexpected pre-read")
}

func exerciseDisable(t *testing.T, repo repository.UserRepository) {
	ctx := t.Context()
	u := model.User{Username: "alex", Email: "old@example.org", Status: model.UserActive}
	if err := repo.Create(ctx, &u); err != nil {
		t.Fatal(err)
	}
	s := NewUserService(noPreRead{repo})
	req := &dto.UsersDisableRequest{ID: u.ID}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if _, err := s.Disable(ctx, req); err != nil {
			t.Error(err)
		}
	}()
	go func() {
		defer wg.Done()
		if _, err := s.Update(ctx, &dto.UpdateUserRequest{ID: u.ID, Email: "new@example.org"}); err != nil {
			t.Error(err)
		}
	}()
	wg.Wait()
	got, err := repo.FindByID(ctx, u.ID)
	if err != nil || got.Status != model.UserDisabled || got.Email != "new@example.org" {
		t.Fatal(got, err)
	}
	again, err := s.Disable(ctx, req)
	if err != nil || again.Email != got.Email || again.Status != model.UserDisabled || !again.UpdatedAt.Equal(got.UpdatedAt) {
		t.Fatal(again, err)
	}
	if err = repo.Delete(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Disable(ctx, req); !errors.Is(err, ErrUserNotFound) {
		t.Fatal(err)
	}
}
