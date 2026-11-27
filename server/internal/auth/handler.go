package auth

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/labstack/echo/v4"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Register(c echo.Context) error {
	var request struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := c.Bind(&request); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Enter your email, verification code, and password."})
	}
	email, err := NormalizeEmail(request.Email)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	if !isSixDigitCode(request.Code) {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Enter the six-digit verification code from your email."})
	}
	if err := ValidatePassword(request.Password); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	user, token, err := h.service.Register(c.Request().Context(), email, request.Password, request.Code)
	if errors.Is(err, ErrEmailExists) {
		return c.JSON(http.StatusConflict, map[string]string{"error": "An account with this email already exists."})
	}
	if errors.Is(err, ErrInvalidCode) {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "The verification code is invalid or expired. Request a new code and try again."})
	}
	if err != nil {
		c.Logger().Errorf("register user: %v", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Could not create your account."})
	}
	SetSessionCookie(c, token, h.service.cookieSecure)
	return c.JSON(http.StatusCreated, map[string]any{"user": user})
}

func (h *Handler) RequestRegistrationCode(c echo.Context) error {
	return h.requestCode(c, codePurposeRegister)
}

func (h *Handler) VerifyRegistrationCode(c echo.Context) error {
	var request struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := c.Bind(&request); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Enter your email and six-digit verification code."})
	}
	email, err := NormalizeEmail(request.Email)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	if !isSixDigitCode(request.Code) {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Enter the six-digit verification code from your email."})
	}
	if err := h.service.VerifyRegistrationCode(c.Request().Context(), email, request.Code); err != nil {
		if errors.Is(err, ErrInvalidCode) {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "The verification code is invalid or expired."})
		}
		c.Logger().Errorf("verify registration email code: %v", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Could not verify your email address."})
	}
	return c.JSON(http.StatusOK, map[string]string{"message": "Email verified. You can now set your password."})
}

func (h *Handler) PasswordLogin(c echo.Context) error {
	var request struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.Bind(&request); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Enter your email and password."})
	}
	email, err := NormalizeEmail(request.Email)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	user, token, err := h.service.LoginWithPassword(c.Request().Context(), email, request.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Email or password is incorrect."})
	}
	if err != nil {
		c.Logger().Errorf("password login: %v", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Could not sign in right now."})
	}
	SetSessionCookie(c, token, h.service.cookieSecure)
	return c.JSON(http.StatusOK, map[string]any{"user": user})
}

func (h *Handler) RequestLoginCode(c echo.Context) error {
	return h.requestCode(c, codePurposeLogin)
}

func (h *Handler) ForgotPassword(c echo.Context) error {
	return h.requestCode(c, codePurposeReset)
}

func (h *Handler) requestCode(c echo.Context, purpose string) error {
	var request struct {
		Email string `json:"email"`
	}
	if err := c.Bind(&request); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Enter a valid email address."})
	}
	email, err := NormalizeEmail(request.Email)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	err = h.service.RequestCode(c.Request().Context(), email, purpose)
	message := "If an account exists for that email, a code has been sent."
	if purpose == codePurposeRegister {
		message = "A verification code has been sent. Check your email."
	}
	if errors.Is(err, ErrEmailExists) {
		return c.JSON(http.StatusConflict, map[string]string{"error": "An account with this email already exists."})
	}
	if errors.Is(err, ErrCodeCooldown) {
		if purpose == codePurposeRegister {
			return c.JSON(http.StatusTooManyRequests, map[string]string{"error": "Please wait a minute before requesting another verification code."})
		}
		return c.JSON(http.StatusOK, map[string]string{"message": message})
	}
	if err != nil {
		c.Logger().Errorf("request email code: %v", err)
		return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "Could not send an email code. Please try again later."})
	}
	return c.JSON(http.StatusOK, map[string]string{"message": message})
}

func (h *Handler) VerifyLoginCode(c echo.Context) error {
	var request struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := c.Bind(&request); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Enter your email and six-digit code."})
	}
	email, err := NormalizeEmail(request.Email)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	if !isSixDigitCode(request.Code) {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Enter the six-digit code from your email."})
	}
	user, token, err := h.service.LoginWithCode(c.Request().Context(), email, request.Code)
	if errors.Is(err, ErrInvalidCode) {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "The code is invalid or expired."})
	}
	if err != nil {
		c.Logger().Errorf("verify email login code: %v", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Could not verify the code."})
	}
	SetSessionCookie(c, token, h.service.cookieSecure)
	return c.JSON(http.StatusOK, map[string]any{"user": user})
}

func (h *Handler) ResetPassword(c echo.Context) error {
	var request struct {
		Email       string `json:"email"`
		Code        string `json:"code"`
		NewPassword string `json:"new_password"`
	}
	if err := c.Bind(&request); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Enter your email, code, and new password."})
	}
	email, err := NormalizeEmail(request.Email)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	if !isSixDigitCode(request.Code) {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Enter the six-digit code from your email."})
	}
	if err := ValidatePassword(request.NewPassword); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	if err := h.service.ResetPassword(c.Request().Context(), email, request.Code, request.NewPassword); err != nil {
		if errors.Is(err, ErrInvalidCode) {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "The code is invalid or expired."})
		}
		c.Logger().Errorf("reset password: %v", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Could not reset your password."})
	}
	ClearSessionCookie(c, h.service.cookieSecure)
	return c.JSON(http.StatusOK, map[string]string{"message": "Password reset. Please sign in with your new password."})
}

func (h *Handler) Me(c echo.Context) error {
	user, ok := UserFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Please sign in to continue."})
	}
	return c.JSON(http.StatusOK, map[string]any{"user": user})
}

func (h *Handler) Rename(c echo.Context) error {
	user, ok := UserFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Please sign in to continue."})
	}
	var request struct {
		Name string `json:"name"`
	}
	if err := c.Bind(&request); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Enter a display name."})
	}
	name := strings.TrimSpace(request.Name)
	if utf8.RuneCountInString(name) < 2 || utf8.RuneCountInString(name) > 80 {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Name must be between 2 and 80 characters."})
	}
	updated, err := h.service.Rename(c.Request().Context(), user.ID, name)
	if err != nil {
		c.Logger().Errorf("rename user: %v", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Could not update your name."})
	}
	return c.JSON(http.StatusOK, map[string]any{"user": updated})
}

func (h *Handler) ChangePassword(c echo.Context) error {
	user, ok := UserFromContext(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Please sign in to continue."})
	}
	var request struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := c.Bind(&request); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Enter your current and new password."})
	}
	if err := ValidatePassword(request.NewPassword); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}
	cookie, cookieErr := c.Cookie(sessionCookieName)
	if cookieErr != nil {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Please sign in again."})
	}
	err := h.service.ChangePassword(c.Request().Context(), user.ID, request.CurrentPassword, request.NewPassword, cookie.Value)
	if errors.Is(err, ErrInvalidCurrentPassword) {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Your current password is incorrect."})
	}
	if err != nil {
		c.Logger().Errorf("change password: %v", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Could not change your password."})
	}
	return c.JSON(http.StatusOK, map[string]string{"message": "Password updated."})
}

func (h *Handler) Logout(c echo.Context) error {
	cookie, err := c.Cookie(sessionCookieName)
	if err == nil && cookie.Value != "" {
		if err := h.service.Logout(c.Request().Context(), cookie.Value); err != nil {
			c.Logger().Errorf("logout: %v", err)
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Could not sign out."})
		}
	}
	ClearSessionCookie(c, h.service.cookieSecure)
	return c.JSON(http.StatusOK, map[string]string{"message": "Signed out."})
}

func isSixDigitCode(value string) bool {
	if len(value) != 6 {
		return false
	}
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

func (s *Service) ContactHandler() echo.HandlerFunc {
	return func(c echo.Context) error {
		var request struct {
			Name    string `json:"name"`
			Email   string `json:"email"`
			Message string `json:"message"`
			Website string `json:"website"`
		}
		if err := c.Bind(&request); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Enter your name, email, and message."})
		}
		if strings.TrimSpace(request.Website) != "" {
			return c.JSON(http.StatusAccepted, map[string]string{"message": "Thanks for reaching out. Your message has been sent."})
		}
		name := strings.TrimSpace(request.Name)
		message := strings.TrimSpace(request.Message)
		if utf8.RuneCountInString(name) < 2 || utf8.RuneCountInString(name) > 80 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Name must be between 2 and 80 characters."})
		}
		email, err := NormalizeEmail(request.Email)
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		if len(message) < 10 || len(message) > 5000 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Message must be between 10 and 5000 characters."})
		}
		if err := s.mailer.SendContact(name, email, message); err != nil {
			c.Logger().Errorf("send contact email: %v", err)
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"error": "Could not send your message. Please try again later."})
		}
		return c.JSON(http.StatusAccepted, map[string]string{"message": "Thanks for reaching out. Your message has been sent."})
	}
}
