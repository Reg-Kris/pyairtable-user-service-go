package handlers

import (
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/pyairtable/pyairtable-user-service-go/internal/models"
	"github.com/pyairtable/pyairtable-user-service-go/internal/services"
)

type Handlers struct {
	services *services.Services
	logger   *slog.Logger
}

type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message,omitempty"`
	Code    int    `json:"code"`
}

type SuccessResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Message string      `json:"message,omitempty"`
}

func New(services *services.Services, logger *slog.Logger) *Handlers {
	return &Handlers{
		services: services,
		logger:   logger,
	}
}

// Ping handles health check requests
func (h *Handlers) Ping(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"status":    "ok",
		"service":   "pyairtable-user-service",
		"timestamp": time.Now(),
	})
}

// CreateUser handles POST /users
func (h *Handlers) CreateUser(c *fiber.Ctx) error {
	var req models.UserCreateRequest
	
	if err := c.BodyParser(&req); err != nil {
		h.logger.Error("Failed to parse create user request", "error", err)
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "invalid_request",
			Message: "Invalid request body",
			Code:    http.StatusBadRequest,
		})
	}
	
	user, err := h.services.UserService.CreateUser(c.Context(), &req)
	if err != nil {
		h.logger.Error("Failed to create user", "error", err, "email", req.Email)
		
		if strings.Contains(err.Error(), "already exists") {
			return c.Status(http.StatusConflict).JSON(ErrorResponse{
				Error:   "user_exists",
				Message: err.Error(),
				Code:    http.StatusConflict,
			})
		}
		
		if strings.Contains(err.Error(), "validation failed") {
			return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
				Error:   "validation_error",
				Message: err.Error(),
				Code:    http.StatusBadRequest,
			})
		}
		
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to create user",
			Code:    http.StatusInternalServerError,
		})
	}
	
	return c.Status(http.StatusCreated).JSON(SuccessResponse{
		Success: true,
		Data:    user,
		Message: "User created successfully",
	})
}

// GetUsers handles GET /users
func (h *Handlers) GetUsers(c *fiber.Ctx) error {
	filter := models.UserSearchFilter{
		Limit:  25,
		Offset: 0,
	}
	
	// Parse query parameters
	if limit := c.Query("limit"); limit != "" {
		if l, err := strconv.Atoi(limit); err == nil && l > 0 && l <= 100 {
			filter.Limit = l
		}
	}
	
	if offset := c.Query("offset"); offset != "" {
		if o, err := strconv.Atoi(offset); err == nil && o >= 0 {
			filter.Offset = o
		}
	}
	
	if tenantID := c.Query("tenant_id"); tenantID != "" {
		if tid, err := strconv.ParseUint(tenantID, 10, 32); err == nil {
			filter.TenantID = uint(tid)
		}
	}
	
	if status := c.Query("status"); status != "" {
		filter.Status = models.UserStatus(status)
	}
	
	if emailVerified := c.Query("email_verified"); emailVerified != "" {
		if ev, err := strconv.ParseBool(emailVerified); err == nil {
			filter.EmailVerified = &ev
		}
	}
	
	filter.SortBy = c.Query("sort_by", "created_at")
	filter.SortOrder = c.Query("sort_order", "desc")
	
	response, err := h.services.UserService.ListUsers(c.Context(), filter)
	if err != nil {
		h.logger.Error("Failed to list users", "error", err)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to retrieve users",
			Code:    http.StatusInternalServerError,
		})
	}
	
	return c.JSON(response)
}

// GetUser handles GET /users/:id
func (h *Handlers) GetUser(c *fiber.Ctx) error {
	userID, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "invalid_id",
			Message: "Invalid user ID",
			Code:    http.StatusBadRequest,
		})
	}
	
	user, err := h.services.UserService.GetUser(c.Context(), uint(userID))
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return c.Status(http.StatusNotFound).JSON(ErrorResponse{
				Error:   "user_not_found",
				Message: "User not found",
				Code:    http.StatusNotFound,
			})
		}
		
		h.logger.Error("Failed to get user", "error", err, "userID", userID)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to retrieve user",
			Code:    http.StatusInternalServerError,
		})
	}
	
	return c.JSON(SuccessResponse{
		Success: true,
		Data:    user,
	})
}

// UpdateUser handles PUT /users/:id
func (h *Handlers) UpdateUser(c *fiber.Ctx) error {
	userID, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "invalid_id",
			Message: "Invalid user ID",
			Code:    http.StatusBadRequest,
		})
	}
	
	var req models.UserUpdateRequest
	if err := c.BodyParser(&req); err != nil {
		h.logger.Error("Failed to parse update user request", "error", err)
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "invalid_request",
			Message: "Invalid request body",
			Code:    http.StatusBadRequest,
		})
	}
	
	user, err := h.services.UserService.UpdateUser(c.Context(), uint(userID), &req)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return c.Status(http.StatusNotFound).JSON(ErrorResponse{
				Error:   "user_not_found",
				Message: "User not found",
				Code:    http.StatusNotFound,
			})
		}
		
		if strings.Contains(err.Error(), "validation failed") {
			return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
				Error:   "validation_error",
				Message: err.Error(),
				Code:    http.StatusBadRequest,
			})
		}
		
		h.logger.Error("Failed to update user", "error", err, "userID", userID)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to update user",
			Code:    http.StatusInternalServerError,
		})
	}
	
	return c.JSON(SuccessResponse{
		Success: true,
		Data:    user,
		Message: "User updated successfully",
	})
}

// DeleteUser handles DELETE /users/:id
func (h *Handlers) DeleteUser(c *fiber.Ctx) error {
	userID, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "invalid_id",
			Message: "Invalid user ID",
			Code:    http.StatusBadRequest,
		})
	}
	
	err = h.services.UserService.DeleteUser(c.Context(), uint(userID))
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return c.Status(http.StatusNotFound).JSON(ErrorResponse{
				Error:   "user_not_found",
				Message: "User not found",
				Code:    http.StatusNotFound,
			})
		}
		
		h.logger.Error("Failed to delete user", "error", err, "userID", userID)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to delete user",
			Code:    http.StatusInternalServerError,
		})
	}
	
	return c.JSON(SuccessResponse{
		Success: true,
		Message: "User deleted successfully",
	})
}

// SearchUsers handles GET /users/search
func (h *Handlers) SearchUsers(c *fiber.Ctx) error {
	filter := models.UserSearchFilter{
		Limit:  25,
		Offset: 0,
	}
	
	// Parse query parameters
	filter.Query = c.Query("q", "")
	
	if limit := c.Query("limit"); limit != "" {
		if l, err := strconv.Atoi(limit); err == nil && l > 0 && l <= 100 {
			filter.Limit = l
		}
	}
	
	if offset := c.Query("offset"); offset != "" {
		if o, err := strconv.Atoi(offset); err == nil && o >= 0 {
			filter.Offset = o
		}
	}
	
	if tenantID := c.Query("tenant_id"); tenantID != "" {
		if tid, err := strconv.ParseUint(tenantID, 10, 32); err == nil {
			filter.TenantID = uint(tid)
		}
	}
	
	if status := c.Query("status"); status != "" {
		filter.Status = models.UserStatus(status)
	}
	
	filter.Department = c.Query("department")
	filter.Company = c.Query("company")
	filter.Location = c.Query("location")
	filter.SortBy = c.Query("sort_by", "created_at")
	filter.SortOrder = c.Query("sort_order", "desc")
	
	response, err := h.services.UserService.SearchUsers(c.Context(), filter)
	if err != nil {
		h.logger.Error("Failed to search users", "error", err)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to search users",
			Code:    http.StatusInternalServerError,
		})
	}
	
	return c.JSON(response)
}

// GetUserProfile handles GET /users/:id/profile
func (h *Handlers) GetUserProfile(c *fiber.Ctx) error {
	userID, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "invalid_id",
			Message: "Invalid user ID",
			Code:    http.StatusBadRequest,
		})
	}
	
	profile, err := h.services.UserService.GetUserProfile(c.Context(), uint(userID))
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return c.Status(http.StatusNotFound).JSON(ErrorResponse{
				Error:   "profile_not_found",
				Message: "User profile not found",
				Code:    http.StatusNotFound,
			})
		}
		
		h.logger.Error("Failed to get user profile", "error", err, "userID", userID)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to retrieve user profile",
			Code:    http.StatusInternalServerError,
		})
	}
	
	return c.JSON(SuccessResponse{
		Success: true,
		Data:    profile,
	})
}

// UpdateUserProfile handles PUT /users/:id/profile
func (h *Handlers) UpdateUserProfile(c *fiber.Ctx) error {
	userID, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "invalid_id",
			Message: "Invalid user ID",
			Code:    http.StatusBadRequest,
		})
	}
	
	var req models.UserProfileUpdateRequest
	if err := c.BodyParser(&req); err != nil {
		h.logger.Error("Failed to parse update profile request", "error", err)
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "invalid_request",
			Message: "Invalid request body",
			Code:    http.StatusBadRequest,
		})
	}
	
	profile, err := h.services.UserService.UpdateUserProfile(c.Context(), uint(userID), &req)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return c.Status(http.StatusNotFound).JSON(ErrorResponse{
				Error:   "profile_not_found",
				Message: "User profile not found",
				Code:    http.StatusNotFound,
			})
		}
		
		h.logger.Error("Failed to update user profile", "error", err, "userID", userID)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to update user profile",
			Code:    http.StatusInternalServerError,
		})
	}
	
	return c.JSON(SuccessResponse{
		Success: true,
		Data:    profile,
		Message: "User profile updated successfully",
	})
}

// GetUserPreferences handles GET /users/:id/preferences
func (h *Handlers) GetUserPreferences(c *fiber.Ctx) error {
	userID, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "invalid_id",
			Message: "Invalid user ID",
			Code:    http.StatusBadRequest,
		})
	}
	
	preferences, err := h.services.UserService.GetUserPreferences(c.Context(), uint(userID))
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return c.Status(http.StatusNotFound).JSON(ErrorResponse{
				Error:   "preferences_not_found",
				Message: "User preferences not found",
				Code:    http.StatusNotFound,
			})
		}
		
		h.logger.Error("Failed to get user preferences", "error", err, "userID", userID)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to retrieve user preferences",
			Code:    http.StatusInternalServerError,
		})
	}
	
	return c.JSON(SuccessResponse{
		Success: true,
		Data:    preferences,
	})
}

// UpdateUserPreferences handles PUT /users/:id/preferences
func (h *Handlers) UpdateUserPreferences(c *fiber.Ctx) error {
	userID, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "invalid_id",
			Message: "Invalid user ID",
			Code:    http.StatusBadRequest,
		})
	}
	
	var req models.UserPreferencesUpdateRequest
	if err := c.BodyParser(&req); err != nil {
		h.logger.Error("Failed to parse update preferences request", "error", err)
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "invalid_request",
			Message: "Invalid request body",
			Code:    http.StatusBadRequest,
		})
	}
	
	preferences, err := h.services.UserService.UpdateUserPreferences(c.Context(), uint(userID), &req)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return c.Status(http.StatusNotFound).JSON(ErrorResponse{
				Error:   "preferences_not_found",
				Message: "User preferences not found",
				Code:    http.StatusNotFound,
			})
		}
		
		h.logger.Error("Failed to update user preferences", "error", err, "userID", userID)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to update user preferences",
			Code:    http.StatusInternalServerError,
		})
	}
	
	return c.JSON(SuccessResponse{
		Success: true,
		Data:    preferences,
		Message: "User preferences updated successfully",
	})
}

// UploadAvatar handles POST /users/:id/avatar
func (h *Handlers) UploadAvatar(c *fiber.Ctx) error {
	userID, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "invalid_id",
			Message: "Invalid user ID",
			Code:    http.StatusBadRequest,
		})
	}
	
	// Parse multipart form
	file, err := c.FormFile("avatar")
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "no_file",
			Message: "No avatar file provided",
			Code:    http.StatusBadRequest,
		})
	}
	
	// Validate file size (max 5MB)
	if file.Size > 5*1024*1024 {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "file_too_large",
			Message: "Avatar file size must be less than 5MB",
			Code:    http.StatusBadRequest,
		})
	}
	
	// Validate file type
	contentType := file.Header.Get("Content-Type")
	allowedTypes := []string{"image/jpeg", "image/jpg", "image/png", "image/gif", "image/webp"}
	isValidType := false
	for _, allowedType := range allowedTypes {
		if contentType == allowedType {
			isValidType = true
			break
		}
	}
	
	if !isValidType {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "invalid_file_type",
			Message: "Avatar must be a valid image file (JPEG, PNG, GIF, WebP)",
			Code:    http.StatusBadRequest,
		})
	}
	
	// Read file content
	src, err := file.Open()
	if err != nil {
		h.logger.Error("Failed to open uploaded file", "error", err)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error:   "file_read_error",
			Message: "Failed to read uploaded file",
			Code:    http.StatusInternalServerError,
		})
	}
	defer src.Close()
	
	fileContent, err := io.ReadAll(src)
	if err != nil {
		h.logger.Error("Failed to read file content", "error", err)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error:   "file_read_error",
			Message: "Failed to read file content",
			Code:    http.StatusInternalServerError,
		})
	}
	
	// Get client IP and user agent for activity logging
	clientIP := c.IP()
	userAgent := c.Get("User-Agent")
	
	// Upload avatar
	avatarURL, err := h.services.UserService.UploadAvatar(c.Context(), uint(userID), fileContent, file.Filename, contentType)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return c.Status(http.StatusNotFound).JSON(ErrorResponse{
				Error:   "user_not_found",
				Message: "User not found",
				Code:    http.StatusNotFound,
			})
		}
		
		h.logger.Error("Failed to upload avatar", "error", err, "userID", userID)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error:   "upload_failed",
			Message: "Failed to upload avatar",
			Code:    http.StatusInternalServerError,
		})
	}
	
	// Log activity with IP and user agent
	h.services.UserService.LogActivity(c.Context(), uint(userID), models.ActivityAvatarUpload, 
		"avatar", strconv.FormatUint(userID, 10), 
		models.JSONField{"avatar_url": avatarURL, "file_size": file.Size}, 
		clientIP, userAgent)
	
	return c.JSON(SuccessResponse{
		Success: true,
		Data: fiber.Map{
			"avatar_url": avatarURL,
		},
		Message: "Avatar uploaded successfully",
	})
}

// DeleteAvatar handles DELETE /users/:id/avatar
func (h *Handlers) DeleteAvatar(c *fiber.Ctx) error {
	userID, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "invalid_id",
			Message: "Invalid user ID",
			Code:    http.StatusBadRequest,
		})
	}
	
	err = h.services.UserService.DeleteAvatar(c.Context(), uint(userID))
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return c.Status(http.StatusNotFound).JSON(ErrorResponse{
				Error:   "user_not_found",
				Message: "User not found",
				Code:    http.StatusNotFound,
			})
		}
		
		h.logger.Error("Failed to delete avatar", "error", err, "userID", userID)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error:   "delete_failed",
			Message: "Failed to delete avatar",
			Code:    http.StatusInternalServerError,
		})
	}
	
	return c.JSON(SuccessResponse{
		Success: true,
		Message: "Avatar deleted successfully",
	})
}

// GetUserActivities handles GET /users/:id/activities
func (h *Handlers) GetUserActivities(c *fiber.Ctx) error {
	userID, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "invalid_id",
			Message: "Invalid user ID",
			Code:    http.StatusBadRequest,
		})
	}
	
	limit := 50
	offset := 0
	
	if limitStr := c.Query("limit"); limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 100 {
			limit = l
		}
	}
	
	if offsetStr := c.Query("offset"); offsetStr != "" {
		if o, err := strconv.Atoi(offsetStr); err == nil && o >= 0 {
			offset = o
		}
	}
	
	activities, err := h.services.UserService.GetUserActivities(c.Context(), uint(userID), limit, offset)
	if err != nil {
		h.logger.Error("Failed to get user activities", "error", err, "userID", userID)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to retrieve user activities",
			Code:    http.StatusInternalServerError,
		})
	}
	
	return c.JSON(SuccessResponse{
		Success: true,
		Data:    activities,
	})
}

// GetUserStats handles GET /users/stats
func (h *Handlers) GetUserStats(c *fiber.Ctx) error {
	tenantID := uint(0)
	if tid := c.Query("tenant_id"); tid != "" {
		if parsed, err := strconv.ParseUint(tid, 10, 32); err == nil {
			tenantID = uint(parsed)
		}
	}
	
	if tenantID == 0 {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error:   "missing_tenant",
			Message: "Tenant ID is required",
			Code:    http.StatusBadRequest,
		})
	}
	
	count, err := h.services.UserService.CountUsers(c.Context(), tenantID)
	if err != nil {
		h.logger.Error("Failed to count users", "error", err, "tenantID", tenantID)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to retrieve user statistics",
			Code:    http.StatusInternalServerError,
		})
	}
	
	return c.JSON(SuccessResponse{
		Success: true,
		Data: fiber.Map{
			"tenant_id":   tenantID,
			"total_users": count,
			"timestamp":   time.Now(),
		},
	})
}

// SetupRoutes configures all the user management routes
func (h *Handlers) SetupRoutes(app *fiber.App) {
	// Health check
	app.Get("/health", h.Ping)
	
	// User management routes
	api := app.Group("/api/v1")
	
	// User CRUD operations
	api.Post("/users", h.CreateUser)                    // Create user
	api.Get("/users", h.GetUsers)                       // List users with pagination
	api.Get("/users/search", h.SearchUsers)             // Search users
	api.Get("/users/stats", h.GetUserStats)             // Get user statistics
	api.Get("/users/:id", h.GetUser)                    // Get user by ID
	api.Put("/users/:id", h.UpdateUser)                 // Update user
	api.Delete("/users/:id", h.DeleteUser)              // Delete user (soft delete)
	
	// User profile operations
	api.Get("/users/:id/profile", h.GetUserProfile)     // Get user profile
	api.Put("/users/:id/profile", h.UpdateUserProfile)  // Update user profile
	
	// User preferences operations  
	api.Get("/users/:id/preferences", h.GetUserPreferences)     // Get user preferences
	api.Put("/users/:id/preferences", h.UpdateUserPreferences)  // Update user preferences
	
	// Avatar operations
	api.Post("/users/:id/avatar", h.UploadAvatar)       // Upload user avatar
	api.Delete("/users/:id/avatar", h.DeleteAvatar)     // Delete user avatar
	
	// Activity operations
	api.Get("/users/:id/activities", h.GetUserActivities) // Get user activities
}