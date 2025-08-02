package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// BaseModel contains common fields for all models
type BaseModel struct {
	ID        uint           `gorm:"primarykey" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"deleted_at,omitempty"`
}

// JSONField custom type for storing JSON data
type JSONField map[string]interface{}

// Value implements the driver.Valuer interface
func (j JSONField) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}
	return json.Marshal(j)
}

// Scan implements the sql.Scanner interface
func (j *JSONField) Scan(value interface{}) error {
	if value == nil {
		*j = make(JSONField)
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("cannot scan %T into JSONField", value)
	}
	return json.Unmarshal(bytes, j)
}

// User represents the main user entity
type User struct {
	BaseModel
	UUID           uuid.UUID     `gorm:"type:uuid;default:gen_random_uuid();uniqueIndex" json:"uuid"`
	Email          string        `gorm:"size:255;uniqueIndex;not null" json:"email" validate:"required,email"`
	Username       string        `gorm:"size:100;uniqueIndex" json:"username" validate:"omitempty,min=3,max=50"`
	FirstName      string        `gorm:"size:100" json:"first_name" validate:"omitempty,max=100"`
	LastName       string        `gorm:"size:100" json:"last_name" validate:"omitempty,max=100"`
	Phone          string        `gorm:"size:20" json:"phone" validate:"omitempty,max=20"`
	AvatarURL      string        `gorm:"size:500" json:"avatar_url"`
	Status         UserStatus    `gorm:"default:'active'" json:"status"`
	EmailVerified  bool          `gorm:"default:false" json:"email_verified"`
	LastLoginAt    *time.Time    `json:"last_login_at"`
	TenantID       uint          `gorm:"index;not null" json:"tenant_id" validate:"required"`
	
	// Relationships
	Profile     UserProfile     `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"profile,omitempty"`
	Preferences UserPreferences `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"preferences,omitempty"`
	Activities  []UserActivity  `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"activities,omitempty"`
}

// UserStatus enum for user status
type UserStatus string

const (
	UserStatusActive    UserStatus = "active"
	UserStatusInactive  UserStatus = "inactive"
	UserStatusSuspended UserStatus = "suspended"
	UserStatusPending   UserStatus = "pending"
)

// UserProfile contains extended user profile information
type UserProfile struct {
	BaseModel
	UserID       uint      `gorm:"uniqueIndex;not null" json:"user_id"`
	Bio          string    `gorm:"type:text" json:"bio"`
	Website      string    `gorm:"size:255" json:"website"`
	Location     string    `gorm:"size:255" json:"location"`
	Company      string    `gorm:"size:255" json:"company"`
	JobTitle     string    `gorm:"size:255" json:"job_title"`
	Department   string    `gorm:"size:255" json:"department"`
	Timezone     string    `gorm:"size:50;default:'UTC'" json:"timezone"`
	Language     string    `gorm:"size:10;default:'en'" json:"language"`
	DateOfBirth  *time.Time `json:"date_of_birth"`
	Gender       string    `gorm:"size:20" json:"gender"`
	CustomFields JSONField `gorm:"type:jsonb" json:"custom_fields"`
	
	// Social links
	SocialLinkedIn string `gorm:"size:255" json:"social_linkedin"`
	SocialTwitter  string `gorm:"size:255" json:"social_twitter"`
	SocialGithub   string `gorm:"size:255" json:"social_github"`
	
	// Profile visibility settings
	ProfileVisibility string `gorm:"size:20;default:'public'" json:"profile_visibility"` // public, private, team
}

// UserPreferences stores user application preferences
type UserPreferences struct {
	BaseModel
	UserID           uint      `gorm:"uniqueIndex;not null" json:"user_id"`
	Theme            string    `gorm:"size:20;default:'light'" json:"theme"` // light, dark, auto
	EmailNotifications bool    `gorm:"default:true" json:"email_notifications"`
	PushNotifications  bool    `gorm:"default:true" json:"push_notifications"`
	NewsletterOptIn    bool    `gorm:"default:false" json:"newsletter_opt_in"`
	TwoFactorEnabled   bool    `gorm:"default:false" json:"two_factor_enabled"`
	DataExportFormat   string  `gorm:"size:20;default:'json'" json:"data_export_format"` // json, csv, xlsx
	DefaultView        string  `gorm:"size:50;default:'grid'" json:"default_view"`
	ItemsPerPage       int     `gorm:"default:25" json:"items_per_page"`
	AutoSave           bool    `gorm:"default:true" json:"auto_save"`
	KeyboardShortcuts  bool    `gorm:"default:true" json:"keyboard_shortcuts"`
	PreferencesData    JSONField `gorm:"type:jsonb" json:"preferences_data"`
}

// UserActivity tracks user actions and events
type UserActivity struct {
	BaseModel
	UserID      uint        `gorm:"index;not null" json:"user_id"`
	Action      string      `gorm:"size:100;not null" json:"action" validate:"required"`
	Resource    string      `gorm:"size:100" json:"resource"`
	ResourceID  string      `gorm:"size:100" json:"resource_id"`
	Description string      `gorm:"type:text" json:"description"`
	IPAddress   string      `gorm:"size:45" json:"ip_address"`
	UserAgent   string      `gorm:"size:500" json:"user_agent"`
	Metadata    JSONField   `gorm:"type:jsonb" json:"metadata"`
	TenantID    uint        `gorm:"index;not null" json:"tenant_id"`
}

// ActivityType enum for common activity types
type ActivityType string

const (
	ActivityLogin         ActivityType = "user.login"
	ActivityLogout        ActivityType = "user.logout"
	ActivityProfileUpdate ActivityType = "user.profile.update"
	ActivityPasswordChange ActivityType = "user.password.change"
	ActivityAvatarUpload  ActivityType = "user.avatar.upload"
	ActivityAccountDelete ActivityType = "user.account.delete"
	ActivityDataExport    ActivityType = "user.data.export"
	ActivityPreferencesUpdate ActivityType = "user.preferences.update"
)

// UserSearchFilter contains filters for user search
type UserSearchFilter struct {
	Query      string     `json:"query"`
	Status     UserStatus `json:"status"`
	TenantID   uint       `json:"tenant_id"`
	Department string     `json:"department"`
	Company    string     `json:"company"`
	Location   string     `json:"location"`
	CreatedAfter  *time.Time `json:"created_after"`
	CreatedBefore *time.Time `json:"created_before"`
	LastLoginAfter  *time.Time `json:"last_login_after"`
	LastLoginBefore *time.Time `json:"last_login_before"`
	EmailVerified   *bool      `json:"email_verified"`
	Limit      int        `json:"limit"`
	Offset     int        `json:"offset"`
	SortBy     string     `json:"sort_by"`
	SortOrder  string     `json:"sort_order"`
}

// PaginationResult contains pagination metadata
type PaginationResult struct {
	Total       int64 `json:"total"`
	Page        int   `json:"page"`
	PerPage     int   `json:"per_page"`
	TotalPages  int   `json:"total_pages"`
	HasNext     bool  `json:"has_next"`
	HasPrevious bool  `json:"has_previous"`
}

// UserListResponse contains paginated user results
type UserListResponse struct {
	Users      []User           `json:"users"`
	Pagination PaginationResult `json:"pagination"`
}

// UserCreateRequest represents the request to create a new user
type UserCreateRequest struct {
	Email     string `json:"email" validate:"required,email"`
	Username  string `json:"username" validate:"omitempty,min=3,max=50"`
	FirstName string `json:"first_name" validate:"omitempty,max=100"`
	LastName  string `json:"last_name" validate:"omitempty,max=100"`
	Phone     string `json:"phone" validate:"omitempty,max=20"`
	TenantID  uint   `json:"tenant_id" validate:"required"`
}

// UserUpdateRequest represents the request to update a user
type UserUpdateRequest struct {
	Username  *string `json:"username" validate:"omitempty,min=3,max=50"`
	FirstName *string `json:"first_name" validate:"omitempty,max=100"`
	LastName  *string `json:"last_name" validate:"omitempty,max=100"`
	Phone     *string `json:"phone" validate:"omitempty,max=20"`
	Status    *UserStatus `json:"status"`
}

// UserProfileUpdateRequest represents the request to update user profile
type UserProfileUpdateRequest struct {
	Bio               *string    `json:"bio"`
	Website           *string    `json:"website"`
	Location          *string    `json:"location"`
	Company           *string    `json:"company"`
	JobTitle          *string    `json:"job_title"`
	Department        *string    `json:"department"`
	Timezone          *string    `json:"timezone"`
	Language          *string    `json:"language"`
	DateOfBirth       *time.Time `json:"date_of_birth"`
	Gender            *string    `json:"gender"`
	CustomFields      JSONField  `json:"custom_fields"`
	SocialLinkedIn    *string    `json:"social_linkedin"`
	SocialTwitter     *string    `json:"social_twitter"`
	SocialGithub      *string    `json:"social_github"`
	ProfileVisibility *string    `json:"profile_visibility"`
}

// UserPreferencesUpdateRequest represents the request to update user preferences
type UserPreferencesUpdateRequest struct {
	Theme              *string   `json:"theme"`
	EmailNotifications *bool     `json:"email_notifications"`
	PushNotifications  *bool     `json:"push_notifications"`
	NewsletterOptIn    *bool     `json:"newsletter_opt_in"`
	TwoFactorEnabled   *bool     `json:"two_factor_enabled"`
	DataExportFormat   *string   `json:"data_export_format"`
	DefaultView        *string   `json:"default_view"`
	ItemsPerPage       *int      `json:"items_per_page"`
	AutoSave           *bool     `json:"auto_save"`
	KeyboardShortcuts  *bool     `json:"keyboard_shortcuts"`
	PreferencesData    JSONField `json:"preferences_data"`
}

// Table names
func (User) TableName() string           { return "users" }
func (UserProfile) TableName() string    { return "user_profiles" }
func (UserPreferences) TableName() string { return "user_preferences" }
func (UserActivity) TableName() string   { return "user_activities" }

// BeforeCreate hook for User model
func (u *User) BeforeCreate(tx *gorm.DB) error {
	if u.UUID == uuid.Nil {
		u.UUID = uuid.New()
	}
	return nil
}