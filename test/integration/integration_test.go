package integration

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/pyairtable/pyairtable-user-service-go/internal/config"
	"github.com/pyairtable/pyairtable-user-service-go/internal/handlers"
	"github.com/pyairtable/pyairtable-user-service-go/internal/models"
	"github.com/pyairtable/pyairtable-user-service-go/internal/repositories"
	"github.com/pyairtable/pyairtable-user-service-go/internal/services"
	"github.com/pyairtable/pyairtable-user-service-go/pkg/database"
	pkglogger "github.com/pyairtable/pyairtable-user-service-go/pkg/logger"
)

type IntegrationTestSuite struct {
	suite.Suite
	app    *fiber.App
	db     *gorm.DB
	logger *slog.Logger
	config *config.Config
}

func (suite *IntegrationTestSuite) SetupSuite() {
	// Setup test environment
	os.Setenv("GO_ENV", "test")
	os.Setenv("DB_NAME", "pyairtable_users_test")
	os.Setenv("LOG_LEVEL", "debug")
	
	// Load configuration
	cfg, err := config.Load()
	suite.Require().NoError(err)
	suite.config = cfg
	
	// Initialize logger
	suite.logger = pkglogger.New(cfg.LogLevel)
	
	// Initialize test database
	suite.initTestDB()
	
	// Initialize app
	suite.app = suite.setupTestApp()
}

func (suite *IntegrationTestSuite) TearDownSuite() {
	// Cleanup test data
	if suite.db != nil {
		suite.cleanupTestDB()
	}
}

func (suite *IntegrationTestSuite) SetupTest() {
	// Clean up data before each test
	if suite.db != nil {
		suite.db.Exec("TRUNCATE TABLE user_activities, user_preferences, user_profiles, users RESTART IDENTITY CASCADE")
	}
}

func (suite *IntegrationTestSuite) initTestDB() {
	// Create test database if it doesn't exist
	masterDB, err := sql.Open("postgres", fmt.Sprintf(
		"host=%s port=%d user=%s password=%s sslmode=%s",
		suite.config.Database.Host,
		suite.config.Database.Port,
		suite.config.Database.User,
		suite.config.Database.Password,
		suite.config.Database.SSLMode,
	))
	suite.Require().NoError(err)
	defer masterDB.Close()
	
	// Create test database
	_, err = masterDB.Exec(fmt.Sprintf("CREATE DATABASE %s", suite.config.Database.Name))
	if err != nil && !isDBExistsError(err) {
		suite.Require().NoError(err)
	}
	
	// Connect to test database
	db, err := database.New(suite.config.Database)
	suite.Require().NoError(err)
	suite.db = db
	
	// Run migrations
	err = suite.db.AutoMigrate(
		&models.User{},
		&models.UserProfile{},
		&models.UserPreferences{},
		&models.UserActivity{},
	)
	suite.Require().NoError(err)
}

func (suite *IntegrationTestSuite) cleanupTestDB() {
	if suite.db != nil {
		// Drop test database
		sqlDB, err := suite.db.DB()
		if err == nil {
			sqlDB.Close()
		}
		
		// Connect to master DB to drop test database
		masterDB, err := sql.Open("postgres", fmt.Sprintf(
			"host=%s port=%d user=%s password=%s sslmode=%s",
			suite.config.Database.Host,
			suite.config.Database.Port,
			suite.config.Database.User,
			suite.config.Database.Password,
			suite.config.Database.SSLMode,
		))
		if err == nil {
			defer masterDB.Close()
			masterDB.Exec(fmt.Sprintf("DROP DATABASE IF EXISTS %s", suite.config.Database.Name))
		}
	}
}

func (suite *IntegrationTestSuite) setupTestApp() *fiber.App {
	// Initialize repositories
	repos := repositories.New(suite.db, nil) // No Redis for integration tests
	
	// Initialize services
	svcs := services.New(repos, suite.config, suite.logger)
	
	// Initialize handlers
	h := handlers.New(svcs, suite.logger)
	
	// Create Fiber app
	app := fiber.New()
	h.SetupRoutes(app)
	
	return app
}

func (suite *IntegrationTestSuite) TestHealthEndpoint() {
	req, _ := http.NewRequest("GET", "/health", nil)
	resp, err := suite.app.Test(req, -1)
	
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), 200, resp.StatusCode)
	
	body, err := io.ReadAll(resp.Body)
	assert.NoError(suite.T(), err)
	assert.Contains(suite.T(), string(body), "pyairtable-user-service")
}

func (suite *IntegrationTestSuite) TestCreateAndGetUser() {
	// Test user creation
	createReq := models.UserCreateRequest{
		Email:     "integration@test.com",
		Username:  "integrationuser",
		FirstName: "Integration",
		LastName:  "Test",
		TenantID:  1,
	}
	
	jsonBody, _ := json.Marshal(createReq)
	req, _ := http.NewRequest("POST", "/api/v1/users", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	
	resp, err := suite.app.Test(req, -1)
	suite.Require().NoError(err)
	suite.Equal(201, resp.StatusCode)
	
	// Parse response to get user ID
	body, _ := io.ReadAll(resp.Body)
	var createResp handlers.SuccessResponse
	err = json.Unmarshal(body, &createResp)
	suite.Require().NoError(err)
	
	userData := createResp.Data.(map[string]interface{})
	userID := int(userData["id"].(float64))
	
	// Test user retrieval
	req, _ = http.NewRequest("GET", fmt.Sprintf("/api/v1/users/%d", userID), nil)
	resp, err = suite.app.Test(req, -1)
	
	suite.NoError(err)
	suite.Equal(200, resp.StatusCode)
	
	body, _ = io.ReadAll(resp.Body)
	var getResp handlers.SuccessResponse
	err = json.Unmarshal(body, &getResp)
	suite.NoError(err)
	
	userData = getResp.Data.(map[string]interface{})
	suite.Equal("integration@test.com", userData["email"])
	suite.Equal("Integration", userData["first_name"])
}

func (suite *IntegrationTestSuite) TestUserCRUDOperations() {
	// Create user
	createReq := models.UserCreateRequest{
		Email:     "crud@test.com",
		Username:  "cruduser",
		FirstName: "CRUD",
		LastName:  "Test",
		TenantID:  1,
	}
	
	userID := suite.createUser(createReq)
	
	// Update user
	updateReq := models.UserUpdateRequest{
		FirstName: stringPtr("Updated"),
		LastName:  stringPtr("User"),
	}
	
	jsonBody, _ := json.Marshal(updateReq)
	req, _ := http.NewRequest("PUT", fmt.Sprintf("/api/v1/users/%d", userID), bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	
	resp, err := suite.app.Test(req, -1)
	suite.NoError(err)
	suite.Equal(200, resp.StatusCode)
	
	// Verify update
	req, _ = http.NewRequest("GET", fmt.Sprintf("/api/v1/users/%d", userID), nil)
	resp, err = suite.app.Test(req, -1)
	suite.NoError(err)
	
	body, _ := io.ReadAll(resp.Body)
	var getResp handlers.SuccessResponse
	json.Unmarshal(body, &getResp)
	
	userData := getResp.Data.(map[string]interface{})
	suite.Equal("Updated", userData["first_name"])
	suite.Equal("User", userData["last_name"])
	
	// Delete user
	req, _ = http.NewRequest("DELETE", fmt.Sprintf("/api/v1/users/%d", userID), nil)
	resp, err = suite.app.Test(req, -1)
	suite.NoError(err)
	suite.Equal(200, resp.StatusCode)
	
	// Verify deletion (should return 404)
	req, _ = http.NewRequest("GET", fmt.Sprintf("/api/v1/users/%d", userID), nil)
	resp, err = suite.app.Test(req, -1)
	suite.NoError(err)
	suite.Equal(404, resp.StatusCode)
}

func (suite *IntegrationTestSuite) TestUserProfileOperations() {
	// Create user
	createReq := models.UserCreateRequest{
		Email:    "profile@test.com",
		Username: "profileuser",
		TenantID: 1,
	}
	
	userID := suite.createUser(createReq)
	
	// Update profile
	profileReq := models.UserProfileUpdateRequest{
		Bio:        stringPtr("Test bio"),
		Company:    stringPtr("Test Company"),
		JobTitle:   stringPtr("Developer"),
		Location:   stringPtr("Test City"),
		Website:    stringPtr("https://test.com"),
		Timezone:   stringPtr("UTC"),
		Language:   stringPtr("en"),
	}
	
	jsonBody, _ := json.Marshal(profileReq)
	req, _ := http.NewRequest("PUT", fmt.Sprintf("/api/v1/users/%d/profile", userID), bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	
	resp, err := suite.app.Test(req, -1)
	suite.NoError(err)
	suite.Equal(200, resp.StatusCode)
	
	// Get profile
	req, _ = http.NewRequest("GET", fmt.Sprintf("/api/v1/users/%d/profile", userID), nil)
	resp, err = suite.app.Test(req, -1)
	suite.NoError(err)
	suite.Equal(200, resp.StatusCode)
	
	body, _ := io.ReadAll(resp.Body)
	var profileResp handlers.SuccessResponse
	json.Unmarshal(body, &profileResp)
	
	profileData := profileResp.Data.(map[string]interface{})
	suite.Equal("Test bio", profileData["bio"])
	suite.Equal("Test Company", profileData["company"])
	suite.Equal("Developer", profileData["job_title"])
}

func (suite *IntegrationTestSuite) TestUserPreferencesOperations() {
	// Create user
	createReq := models.UserCreateRequest{
		Email:    "prefs@test.com",
		Username: "prefsuser",
		TenantID: 1,
	}
	
	userID := suite.createUser(createReq)
	
	// Update preferences
	prefsReq := models.UserPreferencesUpdateRequest{
		Theme:              stringPtr("dark"),
		EmailNotifications: boolPtr(false),
		ItemsPerPage:       intPtr(50),
		AutoSave:           boolPtr(false),
	}
	
	jsonBody, _ := json.Marshal(prefsReq)
	req, _ := http.NewRequest("PUT", fmt.Sprintf("/api/v1/users/%d/preferences", userID), bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	
	resp, err := suite.app.Test(req, -1)
	suite.NoError(err)
	suite.Equal(200, resp.StatusCode)
	
	// Get preferences
	req, _ = http.NewRequest("GET", fmt.Sprintf("/api/v1/users/%d/preferences", userID), nil)
	resp, err = suite.app.Test(req, -1)
	suite.NoError(err)
	suite.Equal(200, resp.StatusCode)
	
	body, _ := io.ReadAll(resp.Body)
	var prefsResp handlers.SuccessResponse
	json.Unmarshal(body, &prefsResp)
	
	prefsData := prefsResp.Data.(map[string]interface{})
	suite.Equal("dark", prefsData["theme"])
	suite.Equal(false, prefsData["email_notifications"])
	suite.Equal(float64(50), prefsData["items_per_page"])
}

func (suite *IntegrationTestSuite) TestUserSearch() {
	// Create multiple users
	users := []models.UserCreateRequest{
		{Email: "search1@test.com", FirstName: "John", LastName: "Doe", TenantID: 1},
		{Email: "search2@test.com", FirstName: "Jane", LastName: "Smith", TenantID: 1},
		{Email: "search3@test.com", FirstName: "Bob", LastName: "Johnson", TenantID: 2},
	}
	
	for _, user := range users {
		suite.createUser(user)
	}
	
	// Search by name
	req, _ := http.NewRequest("GET", "/api/v1/users/search?q=John&tenant_id=1", nil)
	resp, err := suite.app.Test(req, -1)
	suite.NoError(err)
	suite.Equal(200, resp.StatusCode)
	
	body, _ := io.ReadAll(resp.Body)
	var searchResp models.UserListResponse
	json.Unmarshal(body, &searchResp)
	
	suite.GreaterOrEqual(len(searchResp.Users), 1)
}

func (suite *IntegrationTestSuite) TestUserStats() {
	// Create users for different tenants
	users := []models.UserCreateRequest{
		{Email: "stats1@test.com", TenantID: 1},
		{Email: "stats2@test.com", TenantID: 1},
		{Email: "stats3@test.com", TenantID: 2},
	}
	
	for _, user := range users {
		suite.createUser(user)
	}
	
	// Get stats for tenant 1
	req, _ := http.NewRequest("GET", "/api/v1/users/stats?tenant_id=1", nil)
	resp, err := suite.app.Test(req, -1)
	suite.NoError(err)
	suite.Equal(200, resp.StatusCode)
	
	body, _ := io.ReadAll(resp.Body)
	var statsResp handlers.SuccessResponse
	json.Unmarshal(body, &statsResp)
	
	statsData := statsResp.Data.(map[string]interface{})
	suite.Equal(float64(2), statsData["total_users"])
}

// Helper functions
func (suite *IntegrationTestSuite) createUser(req models.UserCreateRequest) int {
	jsonBody, _ := json.Marshal(req)
	httpReq, _ := http.NewRequest("POST", "/api/v1/users", bytes.NewBuffer(jsonBody))
	httpReq.Header.Set("Content-Type", "application/json")
	
	resp, err := suite.app.Test(httpReq, -1)
	suite.Require().NoError(err)
	suite.Require().Equal(201, resp.StatusCode)
	
	body, _ := io.ReadAll(resp.Body)
	var createResp handlers.SuccessResponse
	json.Unmarshal(body, &createResp)
	
	userData := createResp.Data.(map[string]interface{})
	return int(userData["id"].(float64))
}

func stringPtr(s string) *string { return &s }
func boolPtr(b bool) *bool       { return &b }
func intPtr(i int) *int          { return &i }

func isDBExistsError(err error) bool {
	return err != nil && (
		err.Error() == "pq: database \"pyairtable_users_test\" already exists" ||
		err.Error() == "database \"pyairtable_users_test\" already exists")
}

func TestIntegrationSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration tests in short mode")
	}
	
	// Skip if no database is available
	if os.Getenv("SKIP_INTEGRATION_TESTS") == "true" {
		t.Skip("Skipping integration tests")
	}
	
	suite.Run(t, new(IntegrationTestSuite))
}