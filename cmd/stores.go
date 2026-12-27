package main

import (
	"sjb_site/internal/hash"
	"sjb_site/internal/store/dbstore"

	"gorm.io/gorm"
)

// appStores bundles every store the handlers need, so main and the router do
// not have to pass a long list of individual stores around.
type appStores struct {
	users          *dbstore.UserStore
	passwordReset  *dbstore.PasswordResetStore
	groups         *dbstore.GroupStore
	groupUsers     *dbstore.GroupUserStore
	sessions       *dbstore.SessionStore
	menus          *dbstore.MenuStore
	posts          *dbstore.PostStore
	comments       *dbstore.CommentStore
	polls          *dbstore.PollStore
	calendar       *dbstore.CalendarStore
	promos         *dbstore.PromoStore
	promoComments  *dbstore.PromoCommentStore
	activity       *dbstore.ActivityStore
	sjaarsch       *dbstore.SjaarschStore
	stats          *dbstore.StatsStore
	forms          *dbstore.FormStore
	roles          *dbstore.RoleStore
	beer           *dbstore.BeerStore
	mediaAlbums    *dbstore.MediaAlbumStore
	mediaReactions *dbstore.MediaReactionStore
	bromtols       *dbstore.BromtolStore
	downloads      *dbstore.DownloadStore
	music          *dbstore.MusicStore
	afschrijf      *dbstore.AfschrijfStore
	updates        *dbstore.UpdatesStore
	notifications  *dbstore.NotificationStore
}

func newAppStores(db *gorm.DB, passwordHash hash.PasswordHash) appStores {
	return appStores{
		users:          dbstore.NewUserStore(dbstore.NewUserStoreParams{DB: db, PasswordHash: passwordHash}),
		passwordReset:  dbstore.NewPasswordResetStore(dbstore.NewPasswordResetStoreParams{DB: db}),
		groups:         dbstore.NewGroupStore(dbstore.NewGroupStoreParams{DB: db}),
		groupUsers:     dbstore.NewGroupUserStore(dbstore.NewGroupUserStoreParams{DB: db}),
		sessions:       dbstore.NewSessionStore(dbstore.NewSessionStoreParams{DB: db}),
		menus:          dbstore.NewMenuStore(dbstore.NewMenuStoreParams{DB: db}),
		posts:          dbstore.NewPostStore(dbstore.NewPostStoreParams{DB: db}),
		comments:       dbstore.NewCommentStore(dbstore.NewCommentStoreParams{DB: db}),
		polls:          dbstore.NewPollStore(dbstore.NewPollStoreParams{DB: db}),
		calendar:       dbstore.NewCalendarStore(dbstore.NewCalendarStoreParams{DB: db}),
		promos:         dbstore.NewPromoStore(dbstore.NewPromoStoreParams{DB: db}),
		promoComments:  dbstore.NewPromoCommentStore(dbstore.NewPromoCommentStoreParams{DB: db}),
		activity:       dbstore.NewActivityStore(dbstore.ActivityStoreParams{DB: db}),
		sjaarsch:       dbstore.NewSjaarschStore(dbstore.SjaarschStoreParams{DB: db}),
		stats:          dbstore.NewStatsStore(dbstore.StatsStoreParams{DB: db}),
		forms:          dbstore.NewFormStore(dbstore.FormStoreParams{DB: db}),
		roles:          dbstore.NewRoleStore(dbstore.RoleStoreParams{DB: db}),
		beer:           dbstore.NewBeerStore(dbstore.BeerStoreParams{DB: db}),
		mediaAlbums:    dbstore.NewMediaAlbumStore(dbstore.MediaAlbumStoreParams{DB: db}),
		mediaReactions: dbstore.NewMediaReactionStore(dbstore.MediaReactionStoreParams{DB: db}),
		bromtols:       dbstore.NewBromtolStore(dbstore.BromtolStoreParams{DB: db}),
		downloads:      dbstore.NewDownloadStore(dbstore.DownloadStoreParams{DB: db}),
		music:          dbstore.NewMusicStore(dbstore.MusicStoreParams{DB: db}),
		afschrijf:      dbstore.NewAfschrijfStore(dbstore.AfschrijfStoreParams{DB: db}),
		updates:        dbstore.NewUpdatesStore(dbstore.UpdatesStoreParams{DB: db}),
		notifications:  dbstore.NewNotificationStore(dbstore.NotificationStoreParams{DB: db}),
	}
}
