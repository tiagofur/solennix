package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tiagofur/solennix-backend/internal/config"
	"github.com/tiagofur/solennix-backend/internal/models"
	"github.com/tiagofur/solennix-backend/internal/repository"
	"github.com/tiagofur/solennix-backend/internal/services"
)

const signUpEmail = "new@test.dev"

type signUpMethod struct {
	createMethod string
	body         string // JSON fields without the braces
	call         func(*AuthHandler, http.ResponseWriter, *http.Request)
}

func signUpMethods() map[string]signUpMethod {
	return map[string]signUpMethod{
		"email": {
			"Create",
			`"email":"new@test.dev","password":"Test1234!","name":"New User"`,
			(*AuthHandler).Register,
		},
		"google": {"CreateWithOAuth", `"id_token":"valid.token"`, (*AuthHandler).GoogleSignIn},
		"apple":  {"CreateWithOAuth", `"identity_token":"valid.token"`, (*AuthHandler).AppleSignIn},
	}
}

func newSignUpHandler(repo *MockFullUserRepo) *AuthHandler {
	return &AuthHandler{
		userRepo:            repo,
		authService:         services.NewAuthService("test-secret-key-32bytes-minimum!!", 1),
		cfg:                 &config.Config{},
		validateGoogleToken: mockGoogleValidator("google-sub", signUpEmail, "New User"),
		validateAppleToken:  mockAppleValidator("apple-sub", signUpEmail),
	}
}

func TestAuthHandler_SignUp_StoresLanguage(t *testing.T) {
	languages := map[string]struct{ field, want string }{
		"english":            {`,"preferred_language":"en"`, "en"},
		"english region":     {`,"preferred_language":"en-US"`, "en"},
		"spanish":            {`,"preferred_language":"es"`, "es"},
		"missing":            {``, "es"},
		"unsupported":        {`,"preferred_language":"fr"`, "es"},
		"longer than column": {`,"preferred_language":"` + strings.Repeat("x", 300) + `"`, "es"},
	}

	for method, m := range signUpMethods() {
		for name, lang := range languages {
			t.Run(method+"/"+name, func(t *testing.T) {
				repo := new(MockFullUserRepo)
				repo.On("GetByGoogleUserID", mock.Anything, "google-sub").Return(nil, repository.ErrUserNotFound).Maybe()
				repo.On("GetByAppleUserID", mock.Anything, "apple-sub").Return(nil, repository.ErrUserNotFound).Maybe()
				repo.On("GetByEmail", mock.Anything, signUpEmail).Return(nil, fmt.Errorf("not found"))
				repo.On(m.createMethod, mock.Anything, mock.AnythingOfType("*models.User")).
					Run(func(args mock.Arguments) { args.Get(1).(*models.User).ID = uuid.New() }).
					Return(nil)

				req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{"+m.body+lang.field+"}"))
				// The language comes only from the body: the mobile apps report theirs later.
				req.Header.Set("Accept-Language", "en")
				rr := httptest.NewRecorder()
				m.call(newSignUpHandler(repo), rr, req)

				require.Equal(t, http.StatusCreated, rr.Code, rr.Body.String())
				var resp struct {
					User struct {
						PreferredLanguage string `json:"preferred_language"`
					} `json:"user"`
				}
				require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
				assert.Equal(t, lang.want, resp.User.PreferredLanguage)
				repo.AssertExpectations(t)
			})
		}
	}
}

func TestAuthHandler_OAuthSignIn_KeepsExistingAccountLanguage(t *testing.T) {
	for _, method := range []string{"google", "apple"} {
		for _, linked := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/linked=%t", method, linked), func(t *testing.T) {
				user := &models.User{ID: uuid.New(), Email: signUpEmail, PreferredLanguage: "es"}
				lookup, link, sub := "GetByGoogleUserID", "LinkGoogleAccount", "google-sub"
				if method == "apple" {
					lookup, link, sub = "GetByAppleUserID", "LinkAppleAccount", "apple-sub"
				}
				repo := new(MockFullUserRepo)
				if linked {
					repo.On(lookup, mock.Anything, sub).Return(user, nil)
				} else {
					repo.On(lookup, mock.Anything, sub).Return(nil, repository.ErrUserNotFound)
					repo.On("GetByEmail", mock.Anything, signUpEmail).Return(user, nil)
					repo.On(link, mock.Anything, user.ID, sub).Return(nil)
				}

				m := signUpMethods()[method]
				req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{"+m.body+`,"preferred_language":"en"}`))
				rr := httptest.NewRecorder()
				m.call(newSignUpHandler(repo), rr, req)

				require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
				assert.Contains(t, rr.Body.String(), `"preferred_language":"es"`)
				// The mock panics on any call not declared above, such as Update.
				repo.AssertExpectations(t)
			})
		}
	}
}
