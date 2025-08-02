package unit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/pyairtable/pyairtable-user-service-go/internal/handlers"
	"github.com/pyairtable/pyairtable-user-service-go/internal/models"
	"github.com/pyairtable/pyairtable-user-service-go/internal/services"
)

// MockUserService implements services.UserServiceInterface for testing
type MockUserService struct {
	mock.Mock
}

func (m *MockUserService) CreateUser(ctx context.Context, req *models.UserCreateRequest) (*models.User, error) {
	args := m.Called(ctx, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.User), args.Error(1)
}

func (m *MockUserService) GetUser(ctx context.Context, id uint) (*models.User, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.User), args.Error(1)
}

func (m *MockUserService) GetUserByUUID(ctx context.Context, uuid string) (*models.User, error) {
	args := m.Called(ctx, uuid)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.User), args.Error(1)
}

func (m *MockUserService) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	args := m.Called(ctx, email)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.User), args.Error(1)
}

func (m *MockUserService) UpdateUser(ctx context.Context, id uint, req *models.UserUpdateRequest) (*models.User, error) {
	args := m.Called(ctx, id, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.User), args.Error(1)
}

func (m *MockUserService) DeleteUser(ctx context.Context, id uint) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockUserService) ListUsers(ctx context.Context, filter models.UserSearchFilter) (*models.UserListResponse, error) {
	args := m.Called(ctx, filter)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.UserListResponse), args.Error(1)
}

func (m *MockUserService) SearchUsers(ctx context.Context, filter models.UserSearchFilter) (*models.UserListResponse, error) {
	args := m.Called(ctx, filter)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.UserListResponse), args.Error(1)
}

func (m *MockUserService) GetUserProfile(ctx context.Context, userID uint) (*models.UserProfile, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.UserProfile), args.Error(1)
}

func (m *MockUserService) UpdateUserProfile(ctx context.Context, userID uint, req *models.UserProfileUpdateRequest) (*models.UserProfile, error) {
	args := m.Called(ctx, userID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.UserProfile), args.Error(1)
}

func (m *MockUserService) GetUserPreferences(ctx context.Context, userID uint) (*models.UserPreferences, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.UserPreferences), args.Error(1)
}

func (m *MockUserService) UpdateUserPreferences(ctx context.Context, userID uint, req *models.UserPreferencesUpdateRequest) (*models.UserPreferences, error) {
	args := m.Called(ctx, userID, req)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.UserPreferences), args.Error(1)
}

func (m *MockUserService) UploadAvatar(ctx context.Context, userID uint, fileContent []byte, fileName string, contentType string) (string, error) {
	args := m.Called(ctx, userID, fileContent, fileName, contentType)
	return args.String(0), args.Error(1)
}

func (m *MockUserService) DeleteAvatar(ctx context.Context, userID uint) error {
	args := m.Called(ctx, userID)
	return args.Error(0)
}

func (m *MockUserService) LogActivity(ctx context.Context, userID uint, action models.ActivityType, resource string, resourceID string, metadata models.JSONField, ipAddress string, userAgent string) error {
	args := m.Called(ctx, userID, action, resource, resourceID, metadata, ipAddress, userAgent)
	return args.Error(0)
}

func (m *MockUserService) GetUserActivities(ctx context.Context, userID uint, limit int, offset int) ([]models.UserActivity, error) {
	args := m.Called(ctx, userID, limit, offset)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]models.UserActivity), args.Error(1)
}

func (m *MockUserService) ValidatePermissions(ctx context.Context, userID uint, resource string, action string) (bool, error) {
	args := m.Called(ctx, userID, resource, action)
	return args.Bool(0), args.Error(1)
}

func (m *MockUserService) CountUsers(ctx context.Context, tenantID uint) (int64, error) {
	args := m.Called(ctx, tenantID)
	return args.Get(0).(int64), args.Error(1)
}

func setupTestApp(mockUserService *MockUserService) (*fiber.App, *handlers.Handlers) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	
	services := &services.Services{
		UserService: mockUserService,
	}
	
	h := handlers.New(services, logger)
	app := fiber.New()
	h.SetupRoutes(app)
	
	return app, h
}

func TestPingHandler(t *testing.T) {
	tests := []struct {
		name           string
		expectedStatus int
		expectedBody   string
	}{
		{
			name:           "ping returns ok",
			expectedStatus: 200,
			expectedBody:   "pyairtable-user-service",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockUserService := new(MockUserService)
			app, _ := setupTestApp(mockUserService)
			
			req, _ := http.NewRequest("GET", "/health", nil)
			resp, err := app.Test(req, -1)
			
			assert.NoError(t, err)
			assert.Equal(t, tt.expectedStatus, resp.StatusCode)
			
			body, err := io.ReadAll(resp.Body)
			assert.NoError(t, err)
			assert.Contains(t, string(body), tt.expectedBody)
		})
	}
}

func TestCreateUserHandler(t *testing.T) {
	tests := []struct {
		name           string
		requestBody    models.UserCreateRequest
		mockSetup      func(*MockUserService)
		expectedStatus int
		expectedError  string
	}{
		{
			name: "successful user creation",
			requestBody: models.UserCreateRequest{
				Email:     "test@example.com",
				FirstName: "John",
				LastName:  "Doe",
				TenantID:  1,
			},
			mockSetup: func(m *MockUserService) {
				expectedUser := &models.User{
					BaseModel: models.BaseModel{ID: 1},
					Email:     "test@example.com",
					FirstName: "John",
					LastName:  "Doe",
					TenantID:  1,
					Status:    models.UserStatusActive,
				}
				m.On("CreateUser", mock.Anything, mock.MatchedBy(func(req *models.UserCreateRequest) bool {
					return req.Email == "test@example.com"
				})).Return(expectedUser, nil)
			},
			expectedStatus: 201,
		},
		{
			name: "invalid request body",
			requestBody: models.UserCreateRequest{
				Email: "invalid-email",
			},
			mockSetup: func(m *MockUserService) {
				m.On("CreateUser", mock.Anything, mock.Anything).Return(nil, fmt.Errorf("validation failed: email is invalid"))
			},
			expectedStatus: 400,
			expectedError:  "validation_error",
		},
		{
			name: "user already exists",
			requestBody: models.UserCreateRequest{
				Email:    "existing@example.com",
				TenantID: 1,
			},
			mockSetup: func(m *MockUserService) {
				m.On("CreateUser", mock.Anything, mock.Anything).Return(nil, fmt.Errorf("user with email existing@example.com already exists"))
			},
			expectedStatus: 409,
			expectedError:  "user_exists",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockUserService := new(MockUserService)
			tt.mockSetup(mockUserService)
			
			app, _ := setupTestApp(mockUserService)
			
			jsonBody, _ := json.Marshal(tt.requestBody)
			req, _ := http.NewRequest("POST", "/api/v1/users", bytes.NewBuffer(jsonBody))
			req.Header.Set("Content-Type", "application/json")
			
			resp, err := app.Test(req, -1)
			
			assert.NoError(t, err)
			assert.Equal(t, tt.expectedStatus, resp.StatusCode)
			
			if tt.expectedError != "" {
				body, _ := io.ReadAll(resp.Body)
				assert.Contains(t, string(body), tt.expectedError)
			}
			
			mockUserService.AssertExpectations(t)
		})
	}
}

func TestGetUserHandler(t *testing.T) {
	tests := []struct {
		name           string
		userID         string
		mockSetup      func(*MockUserService)
		expectedStatus int
		expectedError  string
	}{
		{
			name:   "successful user retrieval",
			userID: "1",
			mockSetup: func(m *MockUserService) {
				expectedUser := &models.User{
					BaseModel: models.BaseModel{ID: 1},
					Email:     "test@example.com",
					FirstName: "John",
					LastName:  "Doe",
				}
				m.On("GetUser", mock.Anything, uint(1)).Return(expectedUser, nil)
			},
			expectedStatus: 200,
		},
		{
			name:   "user not found",
			userID: "999",
			mockSetup: func(m *MockUserService) {
				m.On("GetUser", mock.Anything, uint(999)).Return(nil, fmt.Errorf("user not found"))
			},
			expectedStatus: 404,
			expectedError:  "user_not_found",
		},
		{
			name:           "invalid user ID",
			userID:         "invalid",
			mockSetup:      func(m *MockUserService) {},
			expectedStatus: 400,
			expectedError:  "invalid_id",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockUserService := new(MockUserService)
			tt.mockSetup(mockUserService)
			
			app, _ := setupTestApp(mockUserService)
			
			req, _ := http.NewRequest("GET", "/api/v1/users/"+tt.userID, nil)
			resp, err := app.Test(req, -1)
			
			assert.NoError(t, err)
			assert.Equal(t, tt.expectedStatus, resp.StatusCode)
			
			if tt.expectedError != "" {
				body, _ := io.ReadAll(resp.Body)
				assert.Contains(t, string(body), tt.expectedError)
			}
			
			mockUserService.AssertExpectations(t)
		})
	}
}

func TestUpdateUserHandler(t *testing.T) {
	tests := []struct {
		name           string
		userID         string
		requestBody    models.UserUpdateRequest
		mockSetup      func(*MockUserService)
		expectedStatus int
		expectedError  string
	}{
		{
			name:   "successful user update",
			userID: "1",
			requestBody: models.UserUpdateRequest{
				FirstName: stringPtr("Jane"),
				LastName:  stringPtr("Smith"),
			},
			mockSetup: func(m *MockUserService) {
				expectedUser := &models.User{
					BaseModel: models.BaseModel{ID: 1},
					Email:     "test@example.com",
					FirstName: "Jane",
					LastName:  "Smith",
				}
				m.On("UpdateUser", mock.Anything, uint(1), mock.Anything).Return(expectedUser, nil)
			},
			expectedStatus: 200,
		},
		{
			name:   "user not found",
			userID: "999",
			requestBody: models.UserUpdateRequest{
				FirstName: stringPtr("Jane"),
			},
			mockSetup: func(m *MockUserService) {
				m.On("UpdateUser", mock.Anything, uint(999), mock.Anything).Return(nil, fmt.Errorf("user not found"))
			},
			expectedStatus: 404,
			expectedError:  "user_not_found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockUserService := new(MockUserService)
			tt.mockSetup(mockUserService)
			
			app, _ := setupTestApp(mockUserService)
			
			jsonBody, _ := json.Marshal(tt.requestBody)
			req, _ := http.NewRequest("PUT", "/api/v1/users/"+tt.userID, bytes.NewBuffer(jsonBody))
			req.Header.Set("Content-Type", "application/json")
			
			resp, err := app.Test(req, -1)
			
			assert.NoError(t, err)
			assert.Equal(t, tt.expectedStatus, resp.StatusCode)
			
			if tt.expectedError != "" {
				body, _ := io.ReadAll(resp.Body)
				assert.Contains(t, string(body), tt.expectedError)
			}
			
			mockUserService.AssertExpectations(t)
		})
	}
}

func TestDeleteUserHandler(t *testing.T) {
	tests := []struct {
		name           string
		userID         string
		mockSetup      func(*MockUserService)
		expectedStatus int
		expectedError  string
	}{
		{
			name:   "successful user deletion",
			userID: "1",
			mockSetup: func(m *MockUserService) {
				m.On("DeleteUser", mock.Anything, uint(1)).Return(nil)
			},
			expectedStatus: 200,
		},
		{
			name:   "user not found",
			userID: "999",
			mockSetup: func(m *MockUserService) {
				m.On("DeleteUser", mock.Anything, uint(999)).Return(fmt.Errorf("user not found"))
			},
			expectedStatus: 404,
			expectedError:  "user_not_found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockUserService := new(MockUserService)
			tt.mockSetup(mockUserService)
			
			app, _ := setupTestApp(mockUserService)
			
			req, _ := http.NewRequest("DELETE", "/api/v1/users/"+tt.userID, nil)
			resp, err := app.Test(req, -1)
			
			assert.NoError(t, err)
			assert.Equal(t, tt.expectedStatus, resp.StatusCode)
			
			if tt.expectedError != "" {
				body, _ := io.ReadAll(resp.Body)
				assert.Contains(t, string(body), tt.expectedError)
			}
			
			mockUserService.AssertExpectations(t)
		})
	}
}

func TestSearchUsersHandler(t *testing.T) {
	tests := []struct {
		name           string
		queryParams    string
		mockSetup      func(*MockUserService)
		expectedStatus int
	}{
		{
			name:        "successful user search",
			queryParams: "?q=john&limit=10&offset=0",
			mockSetup: func(m *MockUserService) {
				expectedResponse := &models.UserListResponse{
					Users: []models.User{
						{
							BaseModel: models.BaseModel{ID: 1},
							Email:     "john@example.com",
							FirstName: "John",
						},
					},
					Pagination: models.PaginationResult{
						Total:   1,
						Page:    1,
						PerPage: 10,
					},
				}
				m.On("SearchUsers", mock.Anything, mock.MatchedBy(func(filter models.UserSearchFilter) bool {
					return filter.Query == "john" && filter.Limit == 10
				})).Return(expectedResponse, nil)
			},
			expectedStatus: 200,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockUserService := new(MockUserService)
			tt.mockSetup(mockUserService)
			
			app, _ := setupTestApp(mockUserService)
			
			req, _ := http.NewRequest("GET", "/api/v1/users/search"+tt.queryParams, nil)
			resp, err := app.Test(req, -1)
			
			assert.NoError(t, err)
			assert.Equal(t, tt.expectedStatus, resp.StatusCode)
			
			mockUserService.AssertExpectations(t)
		})
	}
}

func TestGetUserStatsHandler(t *testing.T) {
	tests := []struct {
		name           string
		queryParams    string
		mockSetup      func(*MockUserService)
		expectedStatus int
		expectedError  string
	}{
		{
			name:        "successful stats retrieval",
			queryParams: "?tenant_id=1",
			mockSetup: func(m *MockUserService) {
				m.On("CountUsers", mock.Anything, uint(1)).Return(int64(100), nil)
			},
			expectedStatus: 200,
		},
		{
			name:           "missing tenant_id",
			queryParams:    "",
			mockSetup:      func(m *MockUserService) {},
			expectedStatus: 400,
			expectedError:  "missing_tenant",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockUserService := new(MockUserService)
			tt.mockSetup(mockUserService)
			
			app, _ := setupTestApp(mockUserService)
			
			req, _ := http.NewRequest("GET", "/api/v1/users/stats"+tt.queryParams, nil)
			resp, err := app.Test(req, -1)
			
			assert.NoError(t, err)
			assert.Equal(t, tt.expectedStatus, resp.StatusCode)
			
			if tt.expectedError != "" {
				body, _ := io.ReadAll(resp.Body)
				assert.Contains(t, string(body), tt.expectedError)
			}
			
			mockUserService.AssertExpectations(t)
		})
	}
}

// Helper function to create string pointers
func stringPtr(s string) *string {
	return &s
}