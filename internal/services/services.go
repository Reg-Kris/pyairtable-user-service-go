package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/aws/readseekercloser"
	"github.com/aws/aws-sdk-go/service/s3"
	"github.com/go-playground/validator/v10"
	"github.com/pyairtable/pyairtable-user-service-go/internal/config"
	"github.com/pyairtable/pyairtable-user-service-go/internal/models"
	"github.com/pyairtable/pyairtable-user-service-go/internal/repositories"
	"github.com/redis/go-redis/v9"
)

// UserServiceInterface defines the contract for user service operations
type UserServiceInterface interface {
	// User operations
	CreateUser(ctx context.Context, req *models.UserCreateRequest) (*models.User, error)
	GetUser(ctx context.Context, id uint) (*models.User, error)
	GetUserByUUID(ctx context.Context, uuid string) (*models.User, error)
	GetUserByEmail(ctx context.Context, email string) (*models.User, error)
	UpdateUser(ctx context.Context, id uint, req *models.UserUpdateRequest) (*models.User, error)
	DeleteUser(ctx context.Context, id uint) error
	ListUsers(ctx context.Context, filter models.UserSearchFilter) (*models.UserListResponse, error)
	SearchUsers(ctx context.Context, filter models.UserSearchFilter) (*models.UserListResponse, error)
	
	// Profile operations
	GetUserProfile(ctx context.Context, userID uint) (*models.UserProfile, error)
	UpdateUserProfile(ctx context.Context, userID uint, req *models.UserProfileUpdateRequest) (*models.UserProfile, error)
	
	// Preferences operations
	GetUserPreferences(ctx context.Context, userID uint) (*models.UserPreferences, error)
	UpdateUserPreferences(ctx context.Context, userID uint, req *models.UserPreferencesUpdateRequest) (*models.UserPreferences, error)
	
	// Avatar operations
	UploadAvatar(ctx context.Context, userID uint, fileContent []byte, fileName string, contentType string) (string, error)
	DeleteAvatar(ctx context.Context, userID uint) error
	
	// Activity operations
	LogActivity(ctx context.Context, userID uint, action models.ActivityType, resource string, resourceID string, metadata models.JSONField, ipAddress string, userAgent string) error
	GetUserActivities(ctx context.Context, userID uint, limit int, offset int) ([]models.UserActivity, error)
	
	// Utility operations
	ValidatePermissions(ctx context.Context, userID uint, resource string, action string) (bool, error)
	CountUsers(ctx context.Context, tenantID uint) (int64, error)
}

// AuthServiceClient defines the interface for auth service communication
type AuthServiceClient interface {
	ValidatePermissions(ctx context.Context, userID uint, resource string, action string) (bool, error)
}

// EventPublisher defines the interface for publishing events
type EventPublisher interface {
	PublishUserCreated(ctx context.Context, user *models.User) error
	PublishUserUpdated(ctx context.Context, user *models.User, changes map[string]interface{}) error
	PublishUserDeleted(ctx context.Context, userID uint, tenantID uint) error
	PublishProfileUpdated(ctx context.Context, userID uint, profile *models.UserProfile) error
	PublishAvatarUploaded(ctx context.Context, userID uint, avatarURL string) error
}

// S3Client defines the interface for S3 operations
type S3Client interface {
	Upload(ctx context.Context, bucket string, key string, content []byte, contentType string) (string, error)
	Delete(ctx context.Context, bucket string, key string) error
}

// UserService implements UserServiceInterface
type UserService struct {
	repo        repositories.UserRepositoryInterface
	cache       *redis.Client
	validator   *validator.Validate
	logger      *slog.Logger
	authClient  AuthServiceClient
	eventPub    EventPublisher
	s3Client    S3Client
	config      *config.Config
}

// CacheConfig holds cache configuration
type CacheConfig struct {
	UserTTL        time.Duration
	ProfileTTL     time.Duration
	PreferencesTTL time.Duration
}

// NewUserService creates a new user service instance
func NewUserService(
	repo repositories.UserRepositoryInterface,
	cache *redis.Client,
	logger *slog.Logger,
	authClient AuthServiceClient,
	eventPub EventPublisher,
	s3Client S3Client,
	config *config.Config,
) UserServiceInterface {
	return &UserService{
		repo:       repo,
		cache:      cache,
		validator:  validator.New(),
		logger:     logger,
		authClient: authClient,
		eventPub:   eventPub,
		s3Client:   s3Client,
		config:     config,
	}
}

// CreateUser creates a new user with validation and event publishing
func (s *UserService) CreateUser(ctx context.Context, req *models.UserCreateRequest) (*models.User, error) {
	// Validate request
	if err := s.validator.Struct(req); err != nil {
		return nil, fmt.Errorf("validation failed: %w", err)
	}
	
	// Check if user already exists
	if existingUser, _ := s.repo.GetByEmail(ctx, req.Email); existingUser != nil {
		return nil, fmt.Errorf("user with email %s already exists", req.Email)
	}
	
	// Create user model
	user := &models.User{
		Email:     req.Email,
		Username:  req.Username,
		FirstName: req.FirstName,
		LastName:  req.LastName,
		Phone:     req.Phone,
		TenantID:  req.TenantID,
		Status:    models.UserStatusActive,
	}
	
	// Create user in database
	if err := s.repo.Create(ctx, user); err != nil {
		s.logger.Error("Failed to create user", "error", err, "email", req.Email)
		return nil, fmt.Errorf("failed to create user: %w", err)
	}
	
	// Load user with relationships
	createdUser, err := s.repo.GetByID(ctx, user.ID)
	if err != nil {
		s.logger.Error("Failed to load created user", "error", err, "userID", user.ID)
		return nil, fmt.Errorf("failed to load created user: %w", err)
	}
	
	// Cache the user
	s.cacheUser(ctx, createdUser)
	
	// Log activity
	s.LogActivity(ctx, createdUser.ID, models.ActivityLogin, "user", strconv.FormatUint(uint64(createdUser.ID), 10), 
		models.JSONField{"action": "user_created"}, "", "")
	
	// Publish event
	if s.eventPub != nil {
		if err := s.eventPub.PublishUserCreated(ctx, createdUser); err != nil {
			s.logger.Error("Failed to publish user created event", "error", err, "userID", createdUser.ID)
		}
	}
	
	s.logger.Info("User created successfully", "userID", createdUser.ID, "email", createdUser.Email)
	return createdUser, nil
}

// GetUser retrieves a user by ID with caching
func (s *UserService) GetUser(ctx context.Context, id uint) (*models.User, error) {
	// Try cache first
	if cachedUser := s.getCachedUser(ctx, id); cachedUser != nil {
		return cachedUser, nil
	}
	
	// Get from database
	user, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	
	// Cache the user
	s.cacheUser(ctx, user)
	
	return user, nil
}

// GetUserByUUID retrieves a user by UUID
func (s *UserService) GetUserByUUID(ctx context.Context, uuid string) (*models.User, error) {
	return s.repo.GetByUUID(ctx, uuid)
}

// GetUserByEmail retrieves a user by email
func (s *UserService) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	return s.repo.GetByEmail(ctx, email)
}

// UpdateUser updates a user with validation and event publishing
func (s *UserService) UpdateUser(ctx context.Context, id uint, req *models.UserUpdateRequest) (*models.User, error) {
	// Validate request
	if err := s.validator.Struct(req); err != nil {
		return nil, fmt.Errorf("validation failed: %w", err)
	}
	
	// Get existing user
	existingUser, err := s.GetUser(ctx, id)
	if err != nil {
		return nil, err
	}
	
	// Build updates map
	updates := make(map[string]interface{})
	changes := make(map[string]interface{})
	
	if req.Username != nil && *req.Username != existingUser.Username {
		updates["username"] = *req.Username
		changes["username"] = map[string]interface{}{"old": existingUser.Username, "new": *req.Username}
	}
	
	if req.FirstName != nil && *req.FirstName != existingUser.FirstName {
		updates["first_name"] = *req.FirstName
		changes["first_name"] = map[string]interface{}{"old": existingUser.FirstName, "new": *req.FirstName}
	}
	
	if req.LastName != nil && *req.LastName != existingUser.LastName {
		updates["last_name"] = *req.LastName
		changes["last_name"] = map[string]interface{}{"old": existingUser.LastName, "new": *req.LastName}
	}
	
	if req.Phone != nil && *req.Phone != existingUser.Phone {
		updates["phone"] = *req.Phone
		changes["phone"] = map[string]interface{}{"old": existingUser.Phone, "new": *req.Phone}
	}
	
	if req.Status != nil && *req.Status != existingUser.Status {
		updates["status"] = *req.Status
		changes["status"] = map[string]interface{}{"old": existingUser.Status, "new": *req.Status}
	}
	
	// If no changes, return existing user
	if len(updates) == 0 {
		return existingUser, nil
	}
	
	// Update in database
	if err := s.repo.Update(ctx, id, updates); err != nil {
		s.logger.Error("Failed to update user", "error", err, "userID", id)
		return nil, fmt.Errorf("failed to update user: %w", err)
	}
	
	// Invalidate cache
	s.invalidateUserCache(ctx, id)
	
	// Get updated user
	updatedUser, err := s.GetUser(ctx, id)
	if err != nil {
		return nil, err
	}
	
	// Log activity
	s.LogActivity(ctx, updatedUser.ID, models.ActivityProfileUpdate, "user", strconv.FormatUint(uint64(updatedUser.ID), 10), 
		models.JSONField{"changes": changes}, "", "")
	
	// Publish event
	if s.eventPub != nil {
		if err := s.eventPub.PublishUserUpdated(ctx, updatedUser, changes); err != nil {
			s.logger.Error("Failed to publish user updated event", "error", err, "userID", updatedUser.ID)
		}
	}
	
	s.logger.Info("User updated successfully", "userID", updatedUser.ID, "changes", len(changes))
	return updatedUser, nil
}

// DeleteUser soft deletes a user
func (s *UserService) DeleteUser(ctx context.Context, id uint) error {
	// Get existing user
	existingUser, err := s.GetUser(ctx, id)
	if err != nil {
		return err
	}
	
	// Delete from database
	if err := s.repo.Delete(ctx, id); err != nil {
		s.logger.Error("Failed to delete user", "error", err, "userID", id)
		return fmt.Errorf("failed to delete user: %w", err)
	}
	
	// Invalidate cache
	s.invalidateUserCache(ctx, id)
	
	// Log activity
	s.LogActivity(ctx, id, models.ActivityAccountDelete, "user", strconv.FormatUint(uint64(id), 10), 
		models.JSONField{"action": "user_deleted"}, "", "")
	
	// Publish event
	if s.eventPub != nil {
		if err := s.eventPub.PublishUserDeleted(ctx, id, existingUser.TenantID); err != nil {
			s.logger.Error("Failed to publish user deleted event", "error", err, "userID", id)
		}
	}
	
	s.logger.Info("User deleted successfully", "userID", id)
	return nil
}

// ListUsers retrieves users with pagination and filtering
func (s *UserService) ListUsers(ctx context.Context, filter models.UserSearchFilter) (*models.UserListResponse, error) {
	return s.repo.List(ctx, filter)
}

// SearchUsers performs advanced user search
func (s *UserService) SearchUsers(ctx context.Context, filter models.UserSearchFilter) (*models.UserListResponse, error) {
	return s.repo.Search(ctx, filter)
}

// GetUserProfile retrieves a user profile with caching
func (s *UserService) GetUserProfile(ctx context.Context, userID uint) (*models.UserProfile, error) {
	// Try cache first
	if cachedProfile := s.getCachedProfile(ctx, userID); cachedProfile != nil {
		return cachedProfile, nil
	}
	
	// Get from database
	profile, err := s.repo.GetProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	
	// Cache the profile
	s.cacheProfile(ctx, profile)
	
	return profile, nil
}

// UpdateUserProfile updates a user profile with validation
func (s *UserService) UpdateUserProfile(ctx context.Context, userID uint, req *models.UserProfileUpdateRequest) (*models.UserProfile, error) {
	// Build updates map
	updates := s.buildProfileUpdates(req)
	
	// If no changes, return existing profile
	if len(updates) == 0 {
		return s.GetUserProfile(ctx, userID)
	}
	
	// Update in database
	if err := s.repo.UpdateProfile(ctx, userID, updates); err != nil {
		s.logger.Error("Failed to update user profile", "error", err, "userID", userID)
		return nil, fmt.Errorf("failed to update user profile: %w", err)
	}
	
	// Invalidate cache
	s.invalidateProfileCache(ctx, userID)
	
	// Get updated profile
	updatedProfile, err := s.GetUserProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	
	// Log activity
	s.LogActivity(ctx, userID, models.ActivityProfileUpdate, "profile", strconv.FormatUint(uint64(userID), 10), 
		models.JSONField{"updates": updates}, "", "")
	
	// Publish event
	if s.eventPub != nil {
		if err := s.eventPub.PublishProfileUpdated(ctx, userID, updatedProfile); err != nil {
			s.logger.Error("Failed to publish profile updated event", "error", err, "userID", userID)
		}
	}
	
	s.logger.Info("User profile updated successfully", "userID", userID)
	return updatedProfile, nil
}

// GetUserPreferences retrieves user preferences with caching
func (s *UserService) GetUserPreferences(ctx context.Context, userID uint) (*models.UserPreferences, error) {
	// Try cache first
	if cachedPrefs := s.getCachedPreferences(ctx, userID); cachedPrefs != nil {
		return cachedPrefs, nil
	}
	
	// Get from database
	preferences, err := s.repo.GetPreferences(ctx, userID)
	if err != nil {
		return nil, err
	}
	
	// Cache the preferences
	s.cachePreferences(ctx, preferences)
	
	return preferences, nil
}

// UpdateUserPreferences updates user preferences
func (s *UserService) UpdateUserPreferences(ctx context.Context, userID uint, req *models.UserPreferencesUpdateRequest) (*models.UserPreferences, error) {
	// Build updates map
	updates := s.buildPreferencesUpdates(req)
	
	// If no changes, return existing preferences
	if len(updates) == 0 {
		return s.GetUserPreferences(ctx, userID)
	}
	
	// Update in database
	if err := s.repo.UpdatePreferences(ctx, userID, updates); err != nil {
		s.logger.Error("Failed to update user preferences", "error", err, "userID", userID)
		return nil, fmt.Errorf("failed to update user preferences: %w", err)
	}
	
	// Invalidate cache
	s.invalidatePreferencesCache(ctx, userID)
	
	// Get updated preferences
	updatedPreferences, err := s.GetUserPreferences(ctx, userID)
	if err != nil {
		return nil, err
	}
	
	// Log activity
	s.LogActivity(ctx, userID, models.ActivityPreferencesUpdate, "preferences", strconv.FormatUint(uint64(userID), 10), 
		models.JSONField{"updates": updates}, "", "")
	
	s.logger.Info("User preferences updated successfully", "userID", userID)
	return updatedPreferences, nil
}

// UploadAvatar uploads a user avatar to S3
func (s *UserService) UploadAvatar(ctx context.Context, userID uint, fileContent []byte, fileName string, contentType string) (string, error) {
	if s.s3Client == nil {
		return "", fmt.Errorf("S3 client not configured")
	}
	
	// Generate S3 key
	key := fmt.Sprintf("avatars/%d/%s", userID, fileName)
	
	// Upload to S3
	avatarURL, err := s.s3Client.Upload(ctx, s.config.S3.AvatarBucket, key, fileContent, contentType)
	if err != nil {
		s.logger.Error("Failed to upload avatar to S3", "error", err, "userID", userID)
		return "", fmt.Errorf("failed to upload avatar: %w", err)
	}
	
	// Update user avatar URL
	updates := map[string]interface{}{"avatar_url": avatarURL}
	if err := s.repo.Update(ctx, userID, updates); err != nil {
		s.logger.Error("Failed to update user avatar URL", "error", err, "userID", userID)
		return "", fmt.Errorf("failed to update user avatar URL: %w", err)
	}
	
	// Invalidate cache
	s.invalidateUserCache(ctx, userID)
	
	// Log activity
	s.LogActivity(ctx, userID, models.ActivityAvatarUpload, "avatar", strconv.FormatUint(uint64(userID), 10), 
		models.JSONField{"avatar_url": avatarURL}, "", "")
	
	// Publish event
	if s.eventPub != nil {
		if err := s.eventPub.PublishAvatarUploaded(ctx, userID, avatarURL); err != nil {
			s.logger.Error("Failed to publish avatar uploaded event", "error", err, "userID", userID)
		}
	}
	
	s.logger.Info("Avatar uploaded successfully", "userID", userID, "avatarURL", avatarURL)
	return avatarURL, nil
}

// DeleteAvatar deletes a user avatar
func (s *UserService) DeleteAvatar(ctx context.Context, userID uint) error {
	// Get existing user to find current avatar
	user, err := s.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	
	// Remove avatar URL from user
	updates := map[string]interface{}{"avatar_url": ""}
	if err := s.repo.Update(ctx, userID, updates); err != nil {
		s.logger.Error("Failed to remove user avatar URL", "error", err, "userID", userID)
		return fmt.Errorf("failed to remove user avatar URL: %w", err)
	}
	
	// Delete from S3 if configured
	if s.s3Client != nil && user.AvatarURL != "" {
		// Extract key from URL (this would depend on your S3 URL structure)
		key := fmt.Sprintf("avatars/%d/", userID)
		if err := s.s3Client.Delete(ctx, s.config.S3.AvatarBucket, key); err != nil {
			s.logger.Warn("Failed to delete avatar from S3", "error", err, "userID", userID)
		}
	}
	
	// Invalidate cache
	s.invalidateUserCache(ctx, userID)
	
	// Log activity
	s.LogActivity(ctx, userID, models.ActivityAvatarUpload, "avatar", strconv.FormatUint(uint64(userID), 10), 
		models.JSONField{"action": "avatar_deleted"}, "", "")
	
	s.logger.Info("Avatar deleted successfully", "userID", userID)
	return nil
}

// LogActivity creates a user activity record
func (s *UserService) LogActivity(ctx context.Context, userID uint, action models.ActivityType, resource string, resourceID string, metadata models.JSONField, ipAddress string, userAgent string) error {
	// Get user to find tenant ID
	user, err := s.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	
	activity := &models.UserActivity{
		UserID:      userID,
		Action:      string(action),
		Resource:    resource,
		ResourceID:  resourceID,
		IPAddress:   ipAddress,
		UserAgent:   userAgent,
		Metadata:    metadata,
		TenantID:    user.TenantID,
	}
	
	return s.repo.CreateActivity(ctx, activity)
}

// GetUserActivities retrieves user activities
func (s *UserService) GetUserActivities(ctx context.Context, userID uint, limit int, offset int) ([]models.UserActivity, error) {
	return s.repo.GetActivities(ctx, userID, limit, offset)
}

// ValidatePermissions validates user permissions via auth service
func (s *UserService) ValidatePermissions(ctx context.Context, userID uint, resource string, action string) (bool, error) {
	if s.authClient == nil {
		s.logger.Warn("Auth client not configured, skipping permission validation")
		return true, nil
	}
	
	return s.authClient.ValidatePermissions(ctx, userID, resource, action)
}

// CountUsers returns the total number of users for a tenant
func (s *UserService) CountUsers(ctx context.Context, tenantID uint) (int64, error) {
	return s.repo.CountUsers(ctx, tenantID)
}

// Helper methods for caching
func (s *UserService) cacheUser(ctx context.Context, user *models.User) {
	if s.cache == nil {
		return
	}
	
	key := fmt.Sprintf("user:%d", user.ID)
	userJSON, err := json.Marshal(user)
	if err != nil {
		s.logger.Error("Failed to marshal user for cache", "error", err, "userID", user.ID)
		return
	}
	
	if err := s.cache.Set(ctx, key, userJSON, time.Hour).Err(); err != nil {
		s.logger.Error("Failed to cache user", "error", err, "userID", user.ID)
	}
}

func (s *UserService) getCachedUser(ctx context.Context, userID uint) *models.User {
	if s.cache == nil {
		return nil
	}
	
	key := fmt.Sprintf("user:%d", userID)
	userJSON, err := s.cache.Get(ctx, key).Result()
	if err != nil {
		return nil
	}
	
	var user models.User
	if err := json.Unmarshal([]byte(userJSON), &user); err != nil {
		s.logger.Error("Failed to unmarshal cached user", "error", err, "userID", userID)
		return nil
	}
	
	return &user
}

func (s *UserService) invalidateUserCache(ctx context.Context, userID uint) {
	if s.cache == nil {
		return
	}
	
	key := fmt.Sprintf("user:%d", userID)
	if err := s.cache.Del(ctx, key).Err(); err != nil {
		s.logger.Error("Failed to invalidate user cache", "error", err, "userID", userID)
	}
}

func (s *UserService) cacheProfile(ctx context.Context, profile *models.UserProfile) {
	if s.cache == nil {
		return
	}
	
	key := fmt.Sprintf("profile:%d", profile.UserID)
	profileJSON, err := json.Marshal(profile)
	if err != nil {
		s.logger.Error("Failed to marshal profile for cache", "error", err, "userID", profile.UserID)
		return
	}
	
	if err := s.cache.Set(ctx, key, profileJSON, time.Hour).Err(); err != nil {
		s.logger.Error("Failed to cache profile", "error", err, "userID", profile.UserID)
	}
}

func (s *UserService) getCachedProfile(ctx context.Context, userID uint) *models.UserProfile {
	if s.cache == nil {
		return nil
	}
	
	key := fmt.Sprintf("profile:%d", userID)
	profileJSON, err := s.cache.Get(ctx, key).Result()
	if err != nil {
		return nil
	}
	
	var profile models.UserProfile
	if err := json.Unmarshal([]byte(profileJSON), &profile); err != nil {
		s.logger.Error("Failed to unmarshal cached profile", "error", err, "userID", userID)
		return nil
	}
	
	return &profile
}

func (s *UserService) invalidateProfileCache(ctx context.Context, userID uint) {
	if s.cache == nil {
		return
	}
	
	key := fmt.Sprintf("profile:%d", userID)
	if err := s.cache.Del(ctx, key).Err(); err != nil {
		s.logger.Error("Failed to invalidate profile cache", "error", err, "userID", userID)
	}
}

func (s *UserService) cachePreferences(ctx context.Context, preferences *models.UserPreferences) {
	if s.cache == nil {
		return
	}
	
	key := fmt.Sprintf("preferences:%d", preferences.UserID)
	prefsJSON, err := json.Marshal(preferences)
	if err != nil {
		s.logger.Error("Failed to marshal preferences for cache", "error", err, "userID", preferences.UserID)
		return
	}
	
	if err := s.cache.Set(ctx, key, prefsJSON, time.Hour).Err(); err != nil {
		s.logger.Error("Failed to cache preferences", "error", err, "userID", preferences.UserID)
	}
}

func (s *UserService) getCachedPreferences(ctx context.Context, userID uint) *models.UserPreferences {
	if s.cache == nil {
		return nil
	}
	
	key := fmt.Sprintf("preferences:%d", userID)
	prefsJSON, err := s.cache.Get(ctx, key).Result()
	if err != nil {
		return nil
	}
	
	var preferences models.UserPreferences
	if err := json.Unmarshal([]byte(prefsJSON), &preferences); err != nil {
		s.logger.Error("Failed to unmarshal cached preferences", "error", err, "userID", userID)
		return nil
	}
	
	return &preferences
}

func (s *UserService) invalidatePreferencesCache(ctx context.Context, userID uint) {
	if s.cache == nil {
		return
	}
	
	key := fmt.Sprintf("preferences:%d", userID)
	if err := s.cache.Del(ctx, key).Err(); err != nil {
		s.logger.Error("Failed to invalidate preferences cache", "error", err, "userID", userID)
	}
}

// Helper method to build profile updates map
func (s *UserService) buildProfileUpdates(req *models.UserProfileUpdateRequest) map[string]interface{} {
	updates := make(map[string]interface{})
	
	v := reflect.ValueOf(req).Elem()
	t := reflect.TypeOf(req).Elem()
	
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		fieldType := t.Field(i)
		
		if field.IsNil() {
			continue
		}
		
		tag := fieldType.Tag.Get("json")
		if tag != "" && tag != "-" {
			// Remove ",omitempty" if present
			if idx := len(tag); idx > 0 {
				if commaIdx := 0; commaIdx < len(tag) {
					if tag[commaIdx] == ',' {
						tag = tag[:commaIdx]
					}
				}
			}
			
			// Convert Go field name to snake_case database field name
			dbFieldName := tag
			updates[dbFieldName] = field.Elem().Interface()
		}
	}
	
	return updates
}

// Helper method to build preferences updates map
func (s *UserService) buildPreferencesUpdates(req *models.UserPreferencesUpdateRequest) map[string]interface{} {
	updates := make(map[string]interface{})
	
	v := reflect.ValueOf(req).Elem()
	t := reflect.TypeOf(req).Elem()
	
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		fieldType := t.Field(i)
		
		if field.IsNil() {
			continue
		}
		
		tag := fieldType.Tag.Get("json")
		if tag != "" && tag != "-" {
			// Remove ",omitempty" if present
			if idx := len(tag); idx > 0 {
				if commaIdx := 0; commaIdx < len(tag) {
					if tag[commaIdx] == ',' {
						tag = tag[:commaIdx]
					}
				}
			}
			
			// Convert Go field name to snake_case database field name
			dbFieldName := tag
			updates[dbFieldName] = field.Elem().Interface()
		}
	}
	
	return updates
}

// Simple S3 client implementation
type SimpleS3Client struct {
	s3      *s3.S3
	session *session.Session
}

func NewS3Client(region string) S3Client {
	sess := session.Must(session.NewSession(&aws.Config{
		Region: aws.String(region),
	}))
	
	return &SimpleS3Client{
		s3:      s3.New(sess),
		session: sess,
	}
}

func (c *SimpleS3Client) Upload(ctx context.Context, bucket string, key string, content []byte, contentType string) (string, error) {
	input := &s3.PutObjectInput{
		Bucket:      aws.String(bucket),
		Key:         aws.String(key),
		Body:        readseekercloser.ReadSeekCloser(bytes.NewReader(content)),
		ContentType: aws.String(contentType),
	}
	
	_, err := c.s3.PutObjectWithContext(ctx, input)
	if err != nil {
		return "", err
	}
	
	// Return the S3 URL
	url := fmt.Sprintf("https://%s.s3.amazonaws.com/%s", bucket, key)
	return url, nil
}

func (c *SimpleS3Client) Delete(ctx context.Context, bucket string, key string) error {
	input := &s3.DeleteObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	}
	
	_, err := c.s3.DeleteObjectWithContext(ctx, input)
	return err
}

type Services struct {
	UserService UserServiceInterface
	
	config *config.Config
	logger *slog.Logger
	repos  *repositories.Repositories
}

func New(repos *repositories.Repositories, config *config.Config, logger *slog.Logger) *Services {
	// Initialize S3 client if configured
	var s3Client S3Client
	// Note: S3 configuration would be added to config struct
	// if config.S3.Region != "" {
	//     s3Client = NewS3Client(config.S3.Region)
	// }
	
	return &Services{
		UserService: NewUserService(
			repos.UserRepo,
			nil, // Redis client from repos
			logger,
			nil, // Auth client would be injected here
			nil, // Event publisher would be injected here
			s3Client,
			config,
		),
		config: config,
		logger: logger,
		repos:  repos,
	}
}