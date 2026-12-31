package repository

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/tiagofur/solennix-backend/internal/models"
)

func TestUserRepo_NewAccountsStorePreferredLanguage(t *testing.T) {
	pool := openTestPool(t)
	defer pool.Close()
	resetDatabase(t, pool)

	repo := NewUserRepo(pool)
	ctx := context.Background()

	creators := map[string]func(*models.User) error{
		"password": func(u *models.User) error {
			u.PasswordHash = "hash"
			return repo.Create(ctx, u)
		},
		"oauth": func(u *models.User) error {
			googleID := "google-" + uuid.NewString()
			u.GoogleUserID = &googleID
			return repo.CreateWithOAuth(ctx, u)
		},
	}
	languages := []struct{ given, want string }{
		{"en", "en"},
		{"es", "es"},
		{"", "es"},
	}

	for name, create := range creators {
		for _, lang := range languages {
			t.Run(name+"/"+lang.given, func(t *testing.T) {
				user := &models.User{Email: uuid.NewString() + "@test.dev", Name: "Language", Plan: "basic", PreferredLanguage: lang.given}
				if err := create(user); err != nil {
					t.Fatalf("create error = %v", err)
				}
				if user.PreferredLanguage != lang.want {
					t.Errorf("returned PreferredLanguage = %q, want %q", user.PreferredLanguage, lang.want)
				}
				stored, err := repo.GetByID(ctx, user.ID)
				if err != nil {
					t.Fatalf("GetByID() error = %v", err)
				}
				if stored.PreferredLanguage != lang.want {
					t.Errorf("stored PreferredLanguage = %q, want %q", stored.PreferredLanguage, lang.want)
				}
			})
		}
	}
}
