package auth

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
)

func RequireAdmin(emails []string) echo.MiddlewareFunc {
	allowed := make(map[string]struct{}, len(emails))
	for _, email := range emails {
		if normalized := strings.ToLower(strings.TrimSpace(email)); normalized != "" {
			allowed[normalized] = struct{}{}
		}
	}

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			user, ok := UserFromContext(c)
			if !ok {
				return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Please sign in to continue."})
			}
			if _, ok := allowed[strings.ToLower(user.Email)]; !ok {
				return c.JSON(http.StatusForbidden, map[string]string{"error": "Admin access is required."})
			}
			return next(c)
		}
	}
}
