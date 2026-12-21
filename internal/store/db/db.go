package db

import (
	"errors"
	"fmt"
	"os"
	"sjb_site/internal/store"
	"strings"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// open opens a database connection given a database dbName
func open(dbName string) (*gorm.DB, error) {

	password := os.Getenv("DB_PASSWORD")
	user := os.Getenv("DB_USER")
	server := os.Getenv("DB")
	//port := os.Getenv("DB_PORT")

	if dbName == "" {
		dbName = "sjb_site"
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s)/%s?charset=utf8mb4&parseTime=True&loc=Local", user, password, server, dbName)

	config := &gorm.Config{}

	if os.Getenv("env") == "production" {
		config.Logger = logger.Default.LogMode(logger.Silent)
	}

	db, err := gorm.Open(mysql.Open(dsn), config)
	if err != nil {
		return nil, errors.Join(err, errors.New("failed to open database"))
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	err = sqlDB.Ping()
	if err != nil {
		return nil, err
	}

	// make the temp directory if it doesn't exist
	err = os.MkdirAll("/tmp", 0755)
	if err != nil {
		return nil, err
	}

	return db, nil
}

// MustOpen opens a database connection and panics if it fails
func MustOpen(dbName string) *gorm.DB {

	db, err := open(dbName)
	if err != nil {
		panic(err)
	}

	err = db.AutoMigrate(&store.User{}, &store.Session{}, &store.Group{}, &store.GroupUser{}, &store.Parent{}, &store.ParentGroup{}, &store.Post{}, &store.Menu{}, &store.Comment{}, &store.Poll{}, &store.PollOption{}, &store.PollVote{}, &store.CalendarItem{}, &store.Promo{}, &store.ActivityLog{}, &store.SjaarschState{}, &store.Form{}, &store.FormSubmission{}, &store.Role{}, &store.RolePermission{}, &store.UserRole{}, &store.GroupRole{}, &store.BeerAccount{}, &store.BeerArticle{}, &store.BeerTransaction{}, &store.BeerSyncJob{}, &store.BeerSyncState{})

	if err != nil {
		panic(err)
	}

	// GORM's AutoMigrate only checks the column's base type for enums, so
	// changes to the allowed values have to be migrated explicitly.
	if err := migrateGroupTypeEnum(db); err != nil {
		panic(err)
	}

	return db
}

func migrateGroupTypeEnum(db *gorm.DB) error {
	var columnType string
	err := db.Raw(`
		SELECT COLUMN_TYPE
		FROM information_schema.columns
		WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?
	`, "groups", "group_type").Scan(&columnType).Error
	if err != nil {
		return err
	}
	if strings.Contains(strings.ToLower(columnType), "'ondervereniging'") {
		return nil
	}
	return db.Migrator().AlterColumn(&store.Group{}, "GroupType")
}
