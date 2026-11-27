package shortener

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/labstack/echo/v4"

	"goshortner/server/internal/auth"
)

type createRequest struct {
	URL        string `json:"url"`
	CustomCode string `json:"custom_code"`
}

type customLinkCreator interface {
	CreateWithCode(context.Context, string, string, string) (Link, error)
}

type linkUpdater interface {
	Update(context.Context, string, string, string, string) (Link, error)
}

type errorResponse struct {
	Error string `json:"error"`
}

type adminDashboardRepository interface {
	LoadAdminDashboard(context.Context) (AdminDashboard, error)
}

func AdminDashboardHandler(store adminDashboardRepository) echo.HandlerFunc {
	return func(c echo.Context) error {
		dashboard, err := store.LoadAdminDashboard(c.Request().Context())
		if err != nil {
			c.Logger().Errorf("load admin dashboard: %v", err)
			return c.JSON(http.StatusInternalServerError, errorResponse{Error: "Could not load the admin dashboard."})
		}
		return c.JSON(http.StatusOK, dashboard)
	}
}

func CreateHandler(store Repository) echo.HandlerFunc {
	return func(c echo.Context) error {
		user, ok := auth.UserFromContext(c)
		if !ok {
			return c.JSON(http.StatusUnauthorized, errorResponse{Error: "Please sign in to continue."})
		}
		var request createRequest
		if err := c.Bind(&request); err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "Request body must contain a valid URL."})
		}

		originalURL := strings.TrimSpace(request.URL)
		if err := validateURL(originalURL); err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
		}
		customCode := strings.TrimSpace(request.CustomCode)
		if customCode != "" {
			if err := validateShortCode(customCode); err != nil {
				return c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
			}
		}

		var link Link
		var err error
		if customCode != "" {
			creator, ok := store.(customLinkCreator)
			if !ok {
				return c.JSON(http.StatusInternalServerError, errorResponse{Error: "Custom short names are unavailable."})
			}
			link, err = creator.CreateWithCode(c.Request().Context(), user.ID, originalURL, customCode)
		} else {
			link, err = store.Create(c.Request().Context(), user.ID, originalURL)
		}
		if errors.Is(err, ErrCodeTaken) {
			return c.JSON(http.StatusConflict, errorResponse{Error: "That short name is already in use. Choose another one."})
		}
		if err != nil {
			c.Logger().Errorf("create short URL: %v", err)
			return c.JSON(http.StatusInternalServerError, errorResponse{Error: "Could not create a short link."})
		}
		return c.JSON(http.StatusCreated, link)
	}
}

func UpdateHandler(store linkUpdater) echo.HandlerFunc {
	return func(c echo.Context) error {
		user, ok := auth.UserFromContext(c)
		if !ok {
			return c.JSON(http.StatusUnauthorized, errorResponse{Error: "Please sign in to continue."})
		}
		var request struct {
			URL       string `json:"url"`
			ShortCode string `json:"short_code"`
		}
		if err := c.Bind(&request); err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "Enter a valid destination and short name."})
		}
		originalURL := strings.TrimSpace(request.URL)
		if err := validateURL(originalURL); err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
		}
		shortCode := strings.TrimSpace(request.ShortCode)
		if err := validateShortCode(shortCode); err != nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
		}
		link, err := store.Update(c.Request().Context(), user.ID, c.Param("code"), shortCode, originalURL)
		if errors.Is(err, ErrNotFound) {
			return c.JSON(http.StatusNotFound, errorResponse{Error: "Short link not found."})
		}
		if errors.Is(err, ErrCodeTaken) {
			return c.JSON(http.StatusConflict, errorResponse{Error: "That short name is already in use. Choose another one."})
		}
		if err != nil {
			c.Logger().Errorf("update short URL: %v", err)
			return c.JSON(http.StatusInternalServerError, errorResponse{Error: "Could not update this short link."})
		}
		return c.JSON(http.StatusOK, link)
	}
}

func ListHandler(store Repository) echo.HandlerFunc {
	return func(c echo.Context) error {
		user, ok := auth.UserFromContext(c)
		if !ok {
			return c.JSON(http.StatusUnauthorized, errorResponse{Error: "Please sign in to continue."})
		}
		links, err := store.List(c.Request().Context(), user.ID)
		if err != nil {
			c.Logger().Errorf("list short URLs: %v", err)
			return c.JSON(http.StatusInternalServerError, errorResponse{Error: "Could not load short links."})
		}
		return c.JSON(http.StatusOK, links)
	}
}

func StarHandler(store Repository) echo.HandlerFunc {
	return func(c echo.Context) error {
		user, ok := auth.UserFromContext(c)
		if !ok {
			return c.JSON(http.StatusUnauthorized, errorResponse{Error: "Please sign in to continue."})
		}
		var request struct {
			Starred *bool `json:"starred"`
		}
		if err := c.Bind(&request); err != nil || request.Starred == nil {
			return c.JSON(http.StatusBadRequest, errorResponse{Error: "A starred value is required."})
		}
		link, err := store.SetStarred(c.Request().Context(), user.ID, c.Param("code"), *request.Starred)
		if errors.Is(err, ErrNotFound) {
			return c.JSON(http.StatusNotFound, errorResponse{Error: "Short link not found."})
		}
		if err != nil {
			c.Logger().Errorf("star short URL: %v", err)
			return c.JSON(http.StatusInternalServerError, errorResponse{Error: "Could not update this link."})
		}
		return c.JSON(http.StatusOK, link)
	}
}

func RedirectHandler(store Repository) echo.HandlerFunc {
	return func(c echo.Context) error {
		link, err := store.FindAndIncrement(c.Request().Context(), c.Param("code"))
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return c.JSON(http.StatusNotFound, errorResponse{Error: "Short link not found."})
			}
			c.Logger().Errorf("resolve short URL: %v", err)
			return c.JSON(http.StatusInternalServerError, errorResponse{Error: "Could not open this short link."})
		}
		return c.Redirect(http.StatusFound, link.OriginalURL)
	}
}

func validateURL(value string) error {
	if value == "" {
		return errors.New("Please enter a URL.")
	}
	if len(value) > 2048 {
		return errors.New("URLs must be 2048 characters or fewer.")
	}

	parsed, err := url.ParseRequestURI(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return errors.New("Enter a valid URL starting with http:// or https://.")
	}
	return nil
}

func validateShortCode(value string) error {
	if len(value) < 3 || len(value) > 50 {
		return errors.New("Short names must be between 3 and 50 characters.")
	}
	for i, char := range value {
		isLetterOrDigit := char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9'
		if !isLetterOrDigit && char != '-' {
			return errors.New("Short names can use only letters, numbers, and hyphens.")
		}
		if (i == 0 || i == len(value)-1) && !isLetterOrDigit {
			return errors.New("Short names must start and end with a letter or number.")
		}
	}
	return nil
}
