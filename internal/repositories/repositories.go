package repositories

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/pyairtable/pyairtable-user-service-go/internal/models"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// UserRepositoryInterface defines the contract for user repository operations
type UserRepositoryInterface interface {
	// User CRUD operations
	Create(ctx context.Context, user *models.User) error
	GetByID(ctx context.Context, id uint) (*models.User, error)
	GetByUUID(ctx context.Context, uuid string) (*models.User, error)
	GetByEmail(ctx context.Context, email string) (*models.User, error)
	Update(ctx context.Context, id uint, updates map[string]interface{}) error
	Delete(ctx context.Context, id uint) error
	List(ctx context.Context, filter models.UserSearchFilter) (*models.UserListResponse, error)
	Search(ctx context.Context, filter models.UserSearchFilter) (*models.UserListResponse, error)
	
	// Profile operations
	CreateProfile(ctx context.Context, profile *models.UserProfile) error
	GetProfile(ctx context.Context, userID uint) (*models.UserProfile, error)
	UpdateProfile(ctx context.Context, userID uint, updates map[string]interface{}) error
	
	// Preferences operations
	CreatePreferences(ctx context.Context, preferences *models.UserPreferences) error
	GetPreferences(ctx context.Context, userID uint) (*models.UserPreferences, error)
	UpdatePreferences(ctx context.Context, userID uint, updates map[string]interface{}) error
	
	// Activity operations
	CreateActivity(ctx context.Context, activity *models.UserActivity) error
	GetActivities(ctx context.Context, userID uint, limit int, offset int) ([]models.UserActivity, error)
	
	// Bulk operations
	BulkUpdateStatus(ctx context.Context, userIDs []uint, status models.UserStatus) error
	CountUsers(ctx context.Context, tenantID uint) (int64, error)
}

// UserRepository implements UserRepositoryInterface
type UserRepository struct {
	db    *gorm.DB
	redis *redis.Client
}

// NewUserRepository creates a new user repository instance
func NewUserRepository(db *gorm.DB, redis *redis.Client) UserRepositoryInterface {
	return &UserRepository{
		db:    db,
		redis: redis,
	}
}

// Create creates a new user
func (r *UserRepository) Create(ctx context.Context, user *models.User) error {
	err := r.db.WithContext(ctx).Create(user).Error
	if err != nil {
		return fmt.Errorf("failed to create user: %w", err)
	}
	
	// Create default profile and preferences
	profile := &models.UserProfile{
		UserID: user.ID,
	}
	if err := r.CreateProfile(ctx, profile); err != nil {
		return fmt.Errorf("failed to create user profile: %w", err)
	}
	
	preferences := &models.UserPreferences{
		UserID: user.ID,
	}
	if err := r.CreatePreferences(ctx, preferences); err != nil {
		return fmt.Errorf("failed to create user preferences: %w", err)
	}
	
	return nil
}

// GetByID retrieves a user by ID with all relationships
func (r *UserRepository) GetByID(ctx context.Context, id uint) (*models.User, error) {
	var user models.User
	err := r.db.WithContext(ctx).
		Preload("Profile").
		Preload("Preferences").
		First(&user, id).Error
		
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("user not found")
		}
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	
	return &user, nil
}

// GetByUUID retrieves a user by UUID
func (r *UserRepository) GetByUUID(ctx context.Context, uuid string) (*models.User, error) {
	var user models.User
	err := r.db.WithContext(ctx).
		Preload("Profile").
		Preload("Preferences").
		Where("uuid = ?", uuid).
		First(&user).Error
		
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("user not found")
		}
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	
	return &user, nil
}

// GetByEmail retrieves a user by email
func (r *UserRepository) GetByEmail(ctx context.Context, email string) (*models.User, error) {
	var user models.User
	err := r.db.WithContext(ctx).
		Preload("Profile").
		Preload("Preferences").
		Where("email = ?", email).
		First(&user).Error
		
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("user not found")
		}
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	
	return &user, nil
}

// Update updates a user
func (r *UserRepository) Update(ctx context.Context, id uint, updates map[string]interface{}) error {
	result := r.db.WithContext(ctx).Model(&models.User{}).Where("id = ?", id).Updates(updates)
	if result.Error != nil {
		return fmt.Errorf("failed to update user: %w", result.Error)
	}
	
	if result.RowsAffected == 0 {
		return fmt.Errorf("user not found")
	}
	
	return nil
}

// Delete soft deletes a user
func (r *UserRepository) Delete(ctx context.Context, id uint) error {
	result := r.db.WithContext(ctx).Delete(&models.User{}, id)
	if result.Error != nil {
		return fmt.Errorf("failed to delete user: %w", result.Error)
	}
	
	if result.RowsAffected == 0 {
		return fmt.Errorf("user not found")
	}
	
	return nil
}

// List retrieves users with pagination and basic filtering
func (r *UserRepository) List(ctx context.Context, filter models.UserSearchFilter) (*models.UserListResponse, error) {
	var users []models.User
	var total int64
	
	query := r.db.WithContext(ctx).Model(&models.User{})
	
	// Apply basic filters
	if filter.TenantID > 0 {
		query = query.Where("tenant_id = ?", filter.TenantID)
	}
	
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	
	if filter.EmailVerified != nil {
		query = query.Where("email_verified = ?", *filter.EmailVerified)
	}
	
	// Apply date filters
	if filter.CreatedAfter != nil {
		query = query.Where("created_at >= ?", *filter.CreatedAfter)
	}
	
	if filter.CreatedBefore != nil {
		query = query.Where("created_at <= ?", *filter.CreatedBefore)
	}
	
	if filter.LastLoginAfter != nil {
		query = query.Where("last_login_at >= ?", *filter.LastLoginAfter)
	}
	
	if filter.LastLoginBefore != nil {
		query = query.Where("last_login_at <= ?", *filter.LastLoginBefore)
	}
	
	// Count total records
	if err := query.Count(&total).Error; err != nil {
		return nil, fmt.Errorf("failed to count users: %w", err)
	}
	
	// Apply sorting
	sortBy := "created_at"
	if filter.SortBy != "" {
		sortBy = filter.SortBy
	}
	
	sortOrder := "DESC"
	if filter.SortOrder != "" && strings.ToUpper(filter.SortOrder) == "ASC" {
		sortOrder = "ASC"
	}
	
	query = query.Order(fmt.Sprintf("%s %s", sortBy, sortOrder))
	
	// Apply pagination
	limit := 25
	if filter.Limit > 0 && filter.Limit <= 100 {
		limit = filter.Limit
	}
	
	offset := 0
	if filter.Offset > 0 {
		offset = filter.Offset
	}
	
	// Execute query with preloading
	if err := query.Limit(limit).Offset(offset).
		Preload("Profile").
		Preload("Preferences").
		Find(&users).Error; err != nil {
		return nil, fmt.Errorf("failed to list users: %w", err)
	}
	
	// Calculate pagination metadata
	page := (offset / limit) + 1
	totalPages := int((total + int64(limit) - 1) / int64(limit))
	
	pagination := models.PaginationResult{
		Total:       total,
		Page:        page,
		PerPage:     limit,
		TotalPages:  totalPages,
		HasNext:     page < totalPages,
		HasPrevious: page > 1,
	}
	
	return &models.UserListResponse{
		Users:      users,
		Pagination: pagination,
	}, nil
}

// Search performs advanced user search with text matching
func (r *UserRepository) Search(ctx context.Context, filter models.UserSearchFilter) (*models.UserListResponse, error) {
	var users []models.User
	var total int64
	
	query := r.db.WithContext(ctx).Model(&models.User{}).
		Joins("LEFT JOIN user_profiles ON users.id = user_profiles.user_id")
	
	// Apply text search across multiple fields
	if filter.Query != "" {
		searchTerm := "%" + strings.ToLower(filter.Query) + "%"
		query = query.Where(`
			LOWER(users.email) LIKE ? OR 
			LOWER(users.username) LIKE ? OR 
			LOWER(users.first_name) LIKE ? OR 
			LOWER(users.last_name) LIKE ? OR 
			LOWER(user_profiles.company) LIKE ? OR 
			LOWER(user_profiles.department) LIKE ? OR 
			LOWER(user_profiles.location) LIKE ?`,
			searchTerm, searchTerm, searchTerm, searchTerm, 
			searchTerm, searchTerm, searchTerm)
	}
	
	// Apply filters
	if filter.TenantID > 0 {
		query = query.Where("users.tenant_id = ?", filter.TenantID)
	}
	
	if filter.Status != "" {
		query = query.Where("users.status = ?", filter.Status)
	}
	
	if filter.Department != "" {
		query = query.Where("user_profiles.department = ?", filter.Department)
	}
	
	if filter.Company != "" {
		query = query.Where("user_profiles.company = ?", filter.Company)
	}
	
	if filter.Location != "" {
		query = query.Where("user_profiles.location = ?", filter.Location)
	}
	
	// Apply date filters
	if filter.CreatedAfter != nil {
		query = query.Where("users.created_at >= ?", *filter.CreatedAfter)
	}
	
	if filter.CreatedBefore != nil {
		query = query.Where("users.created_at <= ?", *filter.CreatedBefore)
	}
	
	// Count total records
	if err := query.Select("users.id").Distinct().Count(&total).Error; err != nil {
		return nil, fmt.Errorf("failed to count search results: %w", err)
	}
	
	// Apply sorting
	sortBy := "users.created_at"
	if filter.SortBy != "" {
		sortBy = "users." + filter.SortBy
	}
	
	sortOrder := "DESC"
	if filter.SortOrder != "" && strings.ToUpper(filter.SortOrder) == "ASC" {
		sortOrder = "ASC"
	}
	
	query = query.Order(fmt.Sprintf("%s %s", sortBy, sortOrder))
	
	// Apply pagination
	limit := 25
	if filter.Limit > 0 && filter.Limit <= 100 {
		limit = filter.Limit
	}
	
	offset := 0
	if filter.Offset > 0 {
		offset = filter.Offset
	}
	
	// Execute search query
	if err := query.Select("users.*").Distinct().Limit(limit).Offset(offset).
		Preload("Profile").
		Preload("Preferences").
		Find(&users).Error; err != nil {
		return nil, fmt.Errorf("failed to search users: %w", err)
	}
	
	// Calculate pagination metadata
	page := (offset / limit) + 1
	totalPages := int((total + int64(limit) - 1) / int64(limit))
	
	pagination := models.PaginationResult{
		Total:       total,
		Page:        page,
		PerPage:     limit,
		TotalPages:  totalPages,
		HasNext:     page < totalPages,
		HasPrevious: page > 1,
	}
	
	return &models.UserListResponse{
		Users:      users,
		Pagination: pagination,
	}, nil
}

// CreateProfile creates a user profile
func (r *UserRepository) CreateProfile(ctx context.Context, profile *models.UserProfile) error {
	err := r.db.WithContext(ctx).Create(profile).Error
	if err != nil {
		return fmt.Errorf("failed to create user profile: %w", err)
	}
	return nil
}

// GetProfile retrieves a user profile
func (r *UserRepository) GetProfile(ctx context.Context, userID uint) (*models.UserProfile, error) {
	var profile models.UserProfile
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).First(&profile).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("user profile not found")
		}
		return nil, fmt.Errorf("failed to get user profile: %w", err)
	}
	return &profile, nil
}

// UpdateProfile updates a user profile
func (r *UserRepository) UpdateProfile(ctx context.Context, userID uint, updates map[string]interface{}) error {
	result := r.db.WithContext(ctx).Model(&models.UserProfile{}).
		Where("user_id = ?", userID).Updates(updates)
	if result.Error != nil {
		return fmt.Errorf("failed to update user profile: %w", result.Error)
	}
	
	if result.RowsAffected == 0 {
		return fmt.Errorf("user profile not found")
	}
	
	return nil
}

// CreatePreferences creates user preferences
func (r *UserRepository) CreatePreferences(ctx context.Context, preferences *models.UserPreferences) error {
	err := r.db.WithContext(ctx).Create(preferences).Error
	if err != nil {
		return fmt.Errorf("failed to create user preferences: %w", err)
	}
	return nil
}

// GetPreferences retrieves user preferences
func (r *UserRepository) GetPreferences(ctx context.Context, userID uint) (*models.UserPreferences, error) {
	var preferences models.UserPreferences
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).First(&preferences).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmt.Errorf("user preferences not found")
		}
		return nil, fmt.Errorf("failed to get user preferences: %w", err)
	}
	return &preferences, nil
}

// UpdatePreferences updates user preferences
func (r *UserRepository) UpdatePreferences(ctx context.Context, userID uint, updates map[string]interface{}) error {
	result := r.db.WithContext(ctx).Model(&models.UserPreferences{}).
		Where("user_id = ?", userID).Updates(updates)
	if result.Error != nil {
		return fmt.Errorf("failed to update user preferences: %w", result.Error)
	}
	
	if result.RowsAffected == 0 {
		return fmt.Errorf("user preferences not found")
	}
	
	return nil
}

// CreateActivity creates a user activity record
func (r *UserRepository) CreateActivity(ctx context.Context, activity *models.UserActivity) error {
	err := r.db.WithContext(ctx).Create(activity).Error
	if err != nil {
		return fmt.Errorf("failed to create user activity: %w", err)
	}
	return nil
}

// GetActivities retrieves user activities with pagination
func (r *UserRepository) GetActivities(ctx context.Context, userID uint, limit int, offset int) ([]models.UserActivity, error) {
	var activities []models.UserActivity
	
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	
	err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&activities).Error
		
	if err != nil {
		return nil, fmt.Errorf("failed to get user activities: %w", err)
	}
	
	return activities, nil
}

// BulkUpdateStatus updates status for multiple users
func (r *UserRepository) BulkUpdateStatus(ctx context.Context, userIDs []uint, status models.UserStatus) error {
	if len(userIDs) == 0 {
		return fmt.Errorf("no user IDs provided")
	}
	
	result := r.db.WithContext(ctx).Model(&models.User{}).
		Where("id IN ?", userIDs).
		Update("status", status)
		
	if result.Error != nil {
		return fmt.Errorf("failed to bulk update user status: %w", result.Error)
	}
	
	return nil
}

// CountUsers returns the total number of users for a tenant
func (r *UserRepository) CountUsers(ctx context.Context, tenantID uint) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&models.User{}).
		Where("tenant_id = ?", tenantID).
		Count(&count).Error
		
	if err != nil {
		return 0, fmt.Errorf("failed to count users: %w", err)
	}
	
	return count, nil
}

type Repositories struct {
	UserRepo UserRepositoryInterface
	
	db    *gorm.DB
	redis *redis.Client
}

func New(db *gorm.DB, redis *redis.Client) *Repositories {
	return &Repositories{
		UserRepo: NewUserRepository(db, redis),
		db:       db,
		redis:    redis,
	}
}