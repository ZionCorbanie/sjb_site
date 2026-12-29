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

	if err := migrateLegacyDownloads(db); err != nil {
		panic(err)
	}
	err = db.AutoMigrate(&store.User{}, &store.Session{}, &store.PasswordResetToken{}, &store.Group{}, &store.House{}, &store.GroupUser{}, &store.Parent{}, &store.ParentGroup{}, &store.Post{}, &store.Menu{}, &store.Comment{}, &store.Poll{}, &store.PollOption{}, &store.PollVote{}, &store.CalendarItem{}, &store.CalendarAttendance{}, &store.CalendarComment{}, &store.CalendarReminder{}, &store.Notification{}, &store.Promo{}, &store.PromoComment{}, &store.ActivityLog{}, &store.SjaarschState{}, &store.Form{}, &store.FormSubmission{}, &store.Role{}, &store.RolePermission{}, &store.UserRole{}, &store.GroupRole{}, &store.BeerAccount{}, &store.BeerArticle{}, &store.BeerTransaction{}, &store.BeerSyncJob{}, &store.BeerSyncState{}, &store.MediaAlbum{}, &store.MediaReaction{}, &store.Bromtol{}, &store.DownloadSection{}, &store.DownloadItem{}, &store.MusicSection{}, &store.MusicTrack{}, &store.AfschrijfResource{}, &store.AfschrijfReservation{}, &store.AfschrijfReservationResource{}, &store.AfschrijfBlock{})

	if err != nil {
		panic(err)
	}

	// GORM's AutoMigrate only checks the column's base type for enums, so
	// changes to the allowed values have to be migrated explicitly.
	if err := migrateGroupTypeEnum(db); err != nil {
		panic(err)
	}
	if err := migrateBeerAccountDebtorIndex(db); err != nil {
		panic(err)
	}
	if err := migrateDefaultGroupMemberTitles(db); err != nil {
		panic(err)
	}

	return db
}

// migrateDefaultGroupMemberTitles clears legacy titles that merely repeated a
// member's status ("Lid", "Oud-lid", "Meeloper"). Personal titles are optional
// and should start empty for regular memberships.
func migrateDefaultGroupMemberTitles(db *gorm.DB) error {
	return db.Model(&store.GroupUser{}).
		Where("LOWER(TRIM(title)) IN ?", []string{"lid", "oud-lid", "oudlid", "oud lid", "meeloper"}).
		Update("title", "").Error
}

// migrateLegacyDownloads converts the former downloads schema (sections ->
// subsections -> items with a separate title/description) to sections ->
// items directly, preserving an old document title as the optional name. It
// runs before AutoMigrate so the new section_id column can be added nullable,
// backfilled from the subsections and made mandatory before the old columns
// and table are removed.
func migrateLegacyDownloads(db *gorm.DB) error {
	tableExists := func(table string) (bool, error) {
		var count int64
		err := db.Raw(`
			SELECT COUNT(*)
			FROM information_schema.tables
			WHERE table_schema = DATABASE() AND table_name = ?
		`, table).Scan(&count).Error
		return count > 0, err
	}
	columnExists := func(column string) (bool, error) {
		var count int64
		err := db.Raw(`
			SELECT COUNT(*)
			FROM information_schema.columns
			WHERE table_schema = DATABASE() AND table_name = 'download_items' AND column_name = ?
		`, column).Scan(&count).Error
		return count > 0, err
	}

	hasItems, err := tableExists("download_items")
	if err != nil {
		return err
	}
	if hasItems {
		hasSubsectionID, err := columnExists("subsection_id")
		if err != nil {
			return err
		}
		if hasSubsectionID {
			hasSectionID, err := columnExists("section_id")
			if err != nil {
				return err
			}
			if !hasSectionID {
				if err := db.Exec("ALTER TABLE download_items ADD COLUMN section_id bigint unsigned NULL").Error; err != nil {
					return err
				}
			}
			hasSubsections, err := tableExists("download_subsections")
			if err != nil {
				return err
			}
			if hasSubsections {
				if err := db.Exec(`
					UPDATE download_items di
					JOIN download_subsections ds ON ds.id = di.subsection_id
					SET di.section_id = ds.section_id
				`).Error; err != nil {
					return err
				}
			}
			if err := db.Exec("UPDATE download_items SET section_id = 0 WHERE section_id IS NULL").Error; err != nil {
				return err
			}
			if err := db.Exec("ALTER TABLE download_items MODIFY COLUMN section_id bigint unsigned NOT NULL").Error; err != nil {
				return err
			}
			if err := db.Exec("ALTER TABLE download_items DROP COLUMN subsection_id").Error; err != nil {
				return err
			}
			hasTitle, err := columnExists("title")
			if err != nil {
				return err
			}
			hasName, err := columnExists("name")
			if err != nil {
				return err
			}
			if hasTitle && !hasName {
				if err := db.Exec("ALTER TABLE download_items CHANGE COLUMN title name varchar(255) NULL DEFAULT NULL").Error; err != nil {
					return err
				}
			} else if hasTitle {
				if err := db.Exec("ALTER TABLE download_items DROP COLUMN title").Error; err != nil {
					return err
				}
			}
			hasDescription, err := columnExists("description")
			if err != nil {
				return err
			}
			if hasDescription {
				if err := db.Exec("ALTER TABLE download_items DROP COLUMN description").Error; err != nil {
					return err
				}
			}
		}
	}

	hasSubsections, err := tableExists("download_subsections")
	if err != nil {
		return err
	}
	if hasSubsections {
		if err := db.Exec("DROP TABLE download_subsections").Error; err != nil {
			return err
		}
	}
	return nil
}

// migrateBeerAccountDebtorIndex ensures beer_accounts.debtor_number is a
// regular index. The POS can return multiple client records with the same
// debtor number, so this column must not be unique.
func migrateBeerAccountDebtorIndex(db *gorm.DB) error {
	const indexName = "idx_beer_accounts_debtor_number"
	var count int64
	if err := db.Raw(`
		SELECT COUNT(*)
		FROM information_schema.statistics
		WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?
	`, "beer_accounts", indexName).Scan(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return db.Exec("CREATE INDEX " + indexName + " ON beer_accounts (debtor_number)").Error
	}
	var nonUnique int
	if err := db.Raw(`
		SELECT NON_UNIQUE AS non_unique
		FROM information_schema.statistics
		WHERE table_schema = DATABASE() AND table_name = ? AND index_name = ?
		LIMIT 1
	`, "beer_accounts", indexName).Scan(&nonUnique).Error; err != nil {
		return err
	}
	if nonUnique == 1 {
		return nil
	}
	if err := db.Exec("ALTER TABLE beer_accounts DROP INDEX " + indexName).Error; err != nil {
		return err
	}
	return db.Exec("CREATE INDEX " + indexName + " ON beer_accounts (debtor_number)").Error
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
	columnType = strings.ToLower(columnType)
	if strings.Contains(columnType, "'ondervereniging'") && strings.Contains(columnType, "'dispuut'") && strings.Contains(columnType, "'extra'") {
		return nil
	}
	return db.Migrator().AlterColumn(&store.Group{}, "GroupType")
}
