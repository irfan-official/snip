package shortener

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"

	"goshortner/server/internal/auth"
)

func TestCreateAndRedirectShortURL(t *testing.T) {
	e := echo.New()
	store := &testRepository{links: make(map[string]Link)}
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			auth.SetUserContext(c, auth.User{ID: "test-user"})
			return next(c)
		}
	})
	e.POST("/api/v1/urls", CreateHandler(store))
	e.GET("/s/:code", RedirectHandler(store))
	e.PUT("/api/v1/urls/:code/star", StarHandler(store))

	createRequest := httptest.NewRequest(http.MethodPost, "/api/v1/urls", strings.NewReader(`{"url":"https://example.com/a-long-page"}`))
	createRequest.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	createResponse := httptest.NewRecorder()
	e.ServeHTTP(createResponse, createRequest)

	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d; body: %s", createResponse.Code, http.StatusCreated, createResponse.Body.String())
	}

	var link Link
	if err := json.Unmarshal(createResponse.Body.Bytes(), &link); err != nil {
		t.Fatalf("decode created link: %v", err)
	}
	if len(link.ShortCode) != 6 || link.ShortURL != "http://localhost:8080/s/"+link.ShortCode {
		t.Fatalf("unexpected short link: %+v", link)
	}

	starRequest := httptest.NewRequest(http.MethodPut, "/api/v1/urls/"+link.ShortCode+"/star", strings.NewReader(`{"starred":true}`))
	starRequest.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	starResponse := httptest.NewRecorder()
	e.ServeHTTP(starResponse, starRequest)
	if starResponse.Code != http.StatusOK {
		t.Fatalf("star status = %d, want %d; body: %s", starResponse.Code, http.StatusOK, starResponse.Body.String())
	}

	redirectRequest := httptest.NewRequest(http.MethodGet, "/s/"+link.ShortCode, nil)
	redirectResponse := httptest.NewRecorder()
	e.ServeHTTP(redirectResponse, redirectRequest)

	if redirectResponse.Code != http.StatusFound {
		t.Fatalf("redirect status = %d, want %d", redirectResponse.Code, http.StatusFound)
	}
	if got := redirectResponse.Header().Get(echo.HeaderLocation); got != link.OriginalURL {
		t.Fatalf("redirect location = %q, want %q", got, link.OriginalURL)
	}
	links, err := store.List(context.Background(), "test-user")
	if err != nil {
		t.Fatalf("list links: %v", err)
	}
	if got := links[0].Clicks; got != 1 {
		t.Fatalf("click count = %d, want 1", got)
	}
	if !links[0].Starred {
		t.Fatal("link was not starred")
	}
}

func TestCreateRejectsInvalidURLs(t *testing.T) {
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			auth.SetUserContext(c, auth.User{ID: "test-user"})
			return next(c)
		}
	})
	e.POST("/api/v1/urls", CreateHandler(&testRepository{links: make(map[string]Link)}))

	for _, value := range []string{"", "javascript:alert(1)", "example.com", "ftp://example.com"} {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/urls", strings.NewReader(`{"url":`+mustJSON(t, value)+`}`))
		request.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		response := httptest.NewRecorder()
		e.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Errorf("URL %q status = %d, want %d", value, response.Code, http.StatusBadRequest)
		}
	}
}

type testRepository struct {
	links map[string]Link
}

func (r *testRepository) Create(_ context.Context, _ string, originalURL string) (Link, error) {
	link := Link{
		OriginalURL: originalURL,
		ShortCode:   "abc123",
		ShortURL:    "http://localhost:8080/s/abc123",
		CreatedAt:   time.Now().UTC(),
	}
	r.links[link.ShortCode] = link
	return link, nil
}

func (r *testRepository) List(_ context.Context, _ string) ([]Link, error) {
	links := make([]Link, 0, len(r.links))
	for _, link := range r.links {
		links = append(links, link)
	}
	return links, nil
}

func (r *testRepository) SetStarred(_ context.Context, _, code string, starred bool) (Link, error) {
	link, exists := r.links[code]
	if !exists {
		return Link{}, ErrNotFound
	}
	link.Starred = starred
	r.links[code] = link
	return link, nil
}

func (r *testRepository) FindAndIncrement(_ context.Context, code string) (Link, error) {
	link, exists := r.links[code]
	if !exists {
		return Link{}, ErrNotFound
	}
	link.Clicks++
	r.links[code] = link
	return link, nil
}

func mustJSON(t *testing.T, value string) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}
