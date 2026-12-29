package main

import (
	"time"

	beerdomain "sjb_site/internal/beer"
	"sjb_site/internal/geocoding"
	"sjb_site/internal/handlers"
	"sjb_site/internal/handlers/admin"
	afschrijfhandler "sjb_site/internal/handlers/afschrijfmap"
	"sjb_site/internal/handlers/auth"
	beerhandler "sjb_site/internal/handlers/beer"
	"sjb_site/internal/handlers/content"
	downloadhandler "sjb_site/internal/handlers/downloads"
	"sjb_site/internal/handlers/forms"
	mediahandler "sjb_site/internal/handlers/media"
	musichandler "sjb_site/internal/handlers/music"
	notificationshandler "sjb_site/internal/handlers/notifications"
	"sjb_site/internal/handlers/pages"
	"sjb_site/internal/handlers/webalmanak"
	woonkaarthandler "sjb_site/internal/handlers/woonkaart"
	"sjb_site/internal/hash"
	"sjb_site/internal/mail"
	mediafiles "sjb_site/internal/media"
	m "sjb_site/internal/middleware"
	"sjb_site/internal/store"
	pagetemplates "sjb_site/internal/templates/pages"
	"sjb_site/internal/turnstile"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

// routerDeps carries everything the route registrations need.
type routerDeps struct {
	stores             appStores
	auth               *m.AuthMiddleware
	passwordHash       hash.PasswordHash
	sessionCookieName  string
	development        bool
	beerEngine         *beerdomain.Engine
	mailer             mail.Mailer
	appBaseURL         string
	passwordResetTTL   time.Duration
	turnstileSiteKey   string
	turnstileVerifier  turnstile.Verifier
	mediaFiles         *mediafiles.Service
	mediaProcessor     mediafiles.AlbumEnqueuer
	bromtolThumbnailer mediafiles.PDFThumbnailer
	geocoder           geocoding.Geocoder
}

// newRouter builds the full route tree. Routes are grouped by access level:
// public (extern), authentication, member (lid) and admin.
func newRouter(d routerDeps) chi.Router {
	r := chi.NewRouter()
	r.Use(chimiddleware.Compress(5))
	r.Handle("/static/uploads/*", handlers.UploadedFileHandler())
	r.Handle("/static/*", handlers.StaticFileHandler("./static"))

	r.Group(func(r chi.Router) {
		r.Use(
			m.RequestLogger(),
			m.TextHTMLMiddleware,
			d.auth.AddUserToContext,
		)
		r.NotFound(handlers.NewNotFoundHandler().ServeHTTP)

		registerPublicRoutes(r, d)
		registerAuthRoutes(r, d)
		registerMemberRoutes(r, d)
		registerAdminRoutes(r, d)
	})

	return r
}

// registerPublicRoutes holds everything an external visitor can see without
// logging in, including the public form-fill endpoint (which enforces its own
// internal/external access rules).
func registerPublicRoutes(r chi.Router, d routerDeps) {
	s := d.stores

	r.Get("/", content.NewHomeHandler(&content.HomeHandlerParams{
		PostStore:     s.posts,
		MenuStore:     s.menus,
		UpdatesStore:  s.updates,
		LastSeenStore: s.users,
	}).ServeHTTP)

	r.Get("/about", pages.NewAboutHandler().ServeHTTP)
	r.Get("/info", pages.NewInfoHandler().ServeHTTP)

	r.Get("/geschiedenis", handlers.StaticPage(pagetemplates.GeschiedenisPage()))
	r.Get("/pand", handlers.StaticPage(pagetemplates.PandPage()))
	r.Get("/structuur", handlers.StaticPage(pagetemplates.StructuurPage()))
	r.Get("/jaarclubs", handlers.StaticPage(pagetemplates.JaarclubsPage()))
	r.Get("/gilden", handlers.StaticPage(pagetemplates.GildenPage()))
	r.Get("/onderverenigingen", handlers.StaticPage(pagetemplates.OnderverenigingenPage()))
	r.Get("/commissies", handlers.StaticPage(pagetemplates.CommissiesPage()))
	r.Get("/huizen", handlers.StaticPage(pagetemplates.HuizenPage()))
	r.Get("/lid-worden", handlers.StaticPage(pagetemplates.LidWordenPage()))
	r.Get("/studie-carriere", handlers.StaticPage(pagetemplates.StudieCarrierePage()))
	r.Get("/extern", handlers.StaticPage(pagetemplates.ExternPage()))
	r.Get("/oud-leden", handlers.StaticPage(pagetemplates.OudLedenPage()))
	r.Get("/contact", handlers.StaticPage(pagetemplates.ContactPage()))
	r.Get("/ruimteverhuur", handlers.StaticPage(pagetemplates.RuimteverhuurPage()))
	r.Get("/privacy", handlers.StaticPage(pagetemplates.PrivacyPage()))

	r.Get("/post/{postId}", content.NewPostHandler(content.PostHandlerParams{
		PostStore: s.posts,
	}).Show)

	r.Route("/posts", func(r chi.Router) {
		handler := content.NewPostHandler(content.PostHandlerParams{PostStore: s.posts})
		r.Get("/", handler.List)
	})

	r.Get("/menu/{menuId}", content.NewMenuHandler(content.MenuHandlerParams{MenuStore: s.menus}).Day)
	r.Get("/eettafel", content.NewMenuHandler(content.MenuHandlerParams{MenuStore: s.menus}).Eettafel)
	r.Get("/eettafel/{pageId}", content.NewMenuHandler(content.MenuHandlerParams{MenuStore: s.menus}).Week)

	publicFormHandler := forms.NewFormHandler(forms.FormHandlerParams{FormStore: s.forms})
	r.Get("/formulieren/{token}", publicFormHandler.Show)
	r.Post("/formulieren/{token}", publicFormHandler.Submit)
}

// registerAuthRoutes holds login, logout and, during development, registration.
func registerAuthRoutes(r chi.Router, d routerDeps) {
	if d.development {
		r.Route("/register", func(r chi.Router) {
			handler := auth.NewRegisterHandler(auth.RegisterHandlerParams{UserStore: d.stores.users})
			r.Get("/", handler.Show)
			r.Post("/", handler.Register)
		})
	}

	loginHandler := auth.NewLoginHandler(auth.LoginHandlerParams{
		UserStore:         d.stores.users,
		SessionStore:      d.stores.sessions,
		PasswordHash:      d.passwordHash,
		SessionCookieName: d.sessionCookieName,
		TurnstileSiteKey:  d.turnstileSiteKey,
		TurnstileVerifier: d.turnstileVerifier,
	})
	r.Get("/login", loginHandler.Show)
	r.Post("/login", loginHandler.Login)
	r.Post("/logout", loginHandler.Logout)

	passwordResetHandler := auth.NewPasswordResetHandler(auth.PasswordResetHandlerParams{
		UserStore:     d.stores.users,
		PasswordReset: d.stores.passwordReset,
		PasswordHash:  d.passwordHash,
		Mailer:        d.mailer,
		BaseURL:       d.appBaseURL,
		ResetTTL:      d.passwordResetTTL,
	})
	r.Get("/wachtwoord-vergeten", passwordResetHandler.ShowForgotPassword)
	r.Post("/wachtwoord-vergeten", passwordResetHandler.RequestReset)
	r.Get("/wachtwoord-reset/{token}", passwordResetHandler.ShowResetPassword)
	r.Post("/wachtwoord-reset/{token}", passwordResetHandler.ResetPassword)
}

// registerMemberRoutes holds everything that requires a logged-in member.
func registerMemberRoutes(r chi.Router, d routerDeps) {
	s := d.stores

	r.Group(func(r chi.Router) {
		r.Use(d.auth.LoggedIn)

		r.Route("/comments/{postId}", func(r chi.Router) {
			handler := content.NewCommentHandler(content.CommentHandlerParams{
				CommentStore:      s.comments,
				ActivityStore:     s.activity,
				PostStore:         s.posts,
				NotificationStore: s.notifications,
			})
			r.Get("/", handler.List)
			r.Post("/", handler.Create)
			r.Delete("/{commentId}", handler.Delete)
		})

		r.Route("/poll", func(r chi.Router) {
			handler := content.NewPollHandler(content.PollHandlerParams{PollStore: s.polls})
			r.Get("/", handler.Show)
			r.Route("/{pollId}", func(r chi.Router) {
				r.Post("/", handler.Vote)
				r.Delete("/", handler.RemoveVote)
			})
		})

		r.Route("/promo", func(r chi.Router) {
			handler := content.NewPromoHandler(content.PromoHandlerParams{
				PromoStore:        s.promos,
				PromoCommentStore: s.promoComments,
				ActivityStore:     s.activity,
			})
			r.Get("/", handler.Show)
			r.Get("/{promoId}", handler.Popup)
			r.Get("/{promoId}/comments", handler.Comments)
			r.Post("/{promoId}/comments", handler.CreateComment)
			r.Delete("/{promoId}/comments/{commentId}", handler.DeleteComment)
		})

		r.Get("/sjaarsch", content.NewSjaarschHandler(content.SjaarschHandlerParams{SjaarschStore: s.sjaarsch}).Show)

		notificationsHandler := notificationshandler.NewHandler(notificationshandler.HandlerParams{Store: s.notifications})
		r.Route("/meldingen", func(r chi.Router) {
			r.Get("/", notificationsHandler.List)
			r.Get("/teller", notificationsHandler.Count)
			r.Get("/popup", notificationsHandler.Popup)
			r.Post("/gelezen", notificationsHandler.MarkAllRead)
			r.Get("/{notificationId}/open", notificationsHandler.Open)
		})

		registerFormsManageRoutes(r, d)

		beerHandler := beerhandler.NewMemberHandler(beerhandler.MemberHandlerParams{
			BeerStore:      s.beer,
			GroupStore:     s.groups,
			GroupUserStore: s.groupUsers,
		})
		downloadMemberHandler := downloadhandler.NewHandler(downloadhandler.HandlerParams{
			DownloadStore: s.downloads,
			Files:         d.mediaFiles,
		})
		afschrijfHandler := afschrijfhandler.NewHandler(afschrijfhandler.HandlerParams{
			Store:             s.afschrijf,
			ActivityStore:     s.activity,
			NotificationStore: s.notifications,
			Mailer:            d.mailer,
			AppBaseURL:        d.appBaseURL,
		})
		woonkaartHandler := woonkaarthandler.NewHandler(woonkaarthandler.HandlerParams{
			MemberStore: s.users,
			HouseStore:  s.groups,
		})
		todayHandler := content.NewTodayHandler(content.TodayHandlerParams{
			MenuStore:     s.menus,
			CalendarStore: s.calendar,
			PromoStore:    s.promos,
		})
		r.Get("/vandaag", todayHandler.Show)

		r.Route("/leden", func(r chi.Router) {
			r.Get("/", handlers.StaticPage(pagetemplates.MemberHubPage()))
			r.Get("/woonkaart", woonkaartHandler.Index)
			r.Get("/downloads", downloadMemberHandler.Index)
			r.Get("/downloads/bestand/{downloadId}", downloadMemberHandler.File)
			r.Route("/afschrijfmap", func(r chi.Router) {
				r.Get("/", afschrijfHandler.Day)
				r.Get("/nieuw", afschrijfHandler.NewReservation)
				r.Post("/nieuw", afschrijfHandler.CreateReservation)
				r.Post("/voorbeeld", afschrijfHandler.ReservationPreview)
				r.Get("/mijn", afschrijfHandler.MyReservations)
				r.Get("/mijn/{reservationId}/bewerken", afschrijfHandler.EditReservation)
				r.Post("/mijn/{reservationId}", afschrijfHandler.UpdateReservation)
				r.Post("/mijn/{reservationId}/annuleren", afschrijfHandler.CancelReservation)
				r.Get("/object/{resourceId}", afschrijfHandler.Resource)
				r.Get("/reservatie/{reservationId}", afschrijfHandler.ReservationPopup)
				r.Get("/blokkade/{blockId}", afschrijfHandler.BlockPopup)
			})
			r.Get("/beer-en-pas", beerHandler.Personal)
			r.Get("/beer-en-pas/export.csv", beerHandler.ExportPersonalCSV)
			r.Get("/beer-en-pas/groep/{groupId}", beerHandler.Group)
			r.Get("/beer-en-pas/groep/{groupId}/export.csv", beerHandler.ExportGroupCSV)
			r.Get("/webshop", handlers.StaticPage(pagetemplates.MemberWebshopPage()))
		})

		r.Route("/agenda", func(r chi.Router) {
			handler := content.NewCalendarHandler(content.CalendarHandlerParams{
				CalendarStore: s.calendar,
				ActivityStore: s.activity,
			})
			r.Get("/", handler.Show)
			r.Get("/export.ics", handler.ExportICS)
			r.Get("/{day}", handler.Day)
			r.Get("/{eventId}/popup", handler.Popup)
			r.Get("/{eventId}/agenda.ics", handler.EventICS)
			r.Post("/{eventId}/aanwezigheid", handler.SetAttendance)
			r.Get("/{eventId}/reacties", handler.Comments)
			r.Post("/{eventId}/reacties", handler.CreateComment)
			r.Delete("/{eventId}/reacties/{commentId}", handler.DeleteComment)
		})

		registerWebalmanakRoutes(r, d)
		registerMediaRoutes(r, d)
	})
}

// registerMediaRoutes holds the internal media library and album management.
// All routes inherit the LoggedIn middleware of registerMemberRoutes.
func registerMediaRoutes(r chi.Router, d routerDeps) {
	mediaHandler := mediahandler.NewHandler(mediahandler.HandlerParams{
		AlbumStore:    d.stores.mediaAlbums,
		ReactionStore: d.stores.mediaReactions,
		Files:         d.mediaFiles,
		Processor:     d.mediaProcessor,
	})
	musicHandler := musichandler.NewHandler(musichandler.HandlerParams{
		MusicStore: d.stores.music,
		Files:      d.mediaFiles,
	})
	manageHandler := mediahandler.NewManageHandler(mediahandler.ManageHandlerParams{
		AlbumStore:    d.stores.mediaAlbums,
		ReactionStore: d.stores.mediaReactions,
		Files:         d.mediaFiles,
		ActivityStore: d.stores.activity,
		Processor:     d.mediaProcessor,
	})
	bromtolHandler := mediahandler.NewBromtolHandler(mediahandler.BromtolHandlerParams{
		BromtolStore: d.stores.bromtols,
		Files:        d.mediaFiles,
	})
	bromtolManageHandler := mediahandler.NewBromtolManageHandler(mediahandler.BromtolManageHandlerParams{
		BromtolStore:  d.stores.bromtols,
		Files:         d.mediaFiles,
		ActivityStore: d.stores.activity,
		Thumbnailer:   d.bromtolThumbnailer,
	})

	// Home widget endpoint: picks a random photo from a recent published album.
	r.Get("/fotowidget", mediaHandler.PhotoWidget)

	r.Route("/media", func(r chi.Router) {
		r.Get("/", mediaHandler.Index)
		r.Get("/fotos", mediaHandler.Photos)
		r.Get("/fotos/{albumId}", mediaHandler.Album)
		r.Get("/muziek", musicHandler.Index)
		r.Get("/muziek/bestand/{trackId}", musicHandler.File)
		r.Get("/muziek/bestand/{trackId}/download", musicHandler.Download)
		r.Get("/bestand/{albumId}/*", mediaHandler.File)
		r.Get("/thumbnail/{albumId}/{thumbnail}", mediaHandler.Thumbnail)
		r.Get("/foto/{albumId}/*", mediaHandler.Viewer)
		r.Post("/reactie/{albumId}", mediaHandler.React)

		r.Route("/bromtol", func(r chi.Router) {
			r.Get("/", bromtolHandler.List)
			r.Get("/{bromtolId}/pdf", bromtolHandler.PDF)
			r.Get("/{bromtolId}/thumbnail", bromtolHandler.Thumbnail)
			r.Route("/beheer", func(r chi.Router) {
				r.Use(m.RequirePermission(store.PermissionMediaBromtolsManage))
				r.Get("/", bromtolManageHandler.List)
				r.Get("/nieuw", bromtolManageHandler.New)
				r.Post("/", bromtolManageHandler.Create)
				r.Get("/{bromtolId}", bromtolManageHandler.Edit)
				r.Post("/{bromtolId}", bromtolManageHandler.Update)
				r.Post("/{bromtolId}/delete", bromtolManageHandler.Delete)
			})
		})

		r.Route("/beheer", func(r chi.Router) {
			r.Use(m.RequirePermission(store.PermissionMediaAlbumsManage))
			r.Get("/", manageHandler.List)
			r.Get("/nieuw", manageHandler.New)
			r.Post("/", manageHandler.Create)
			r.Get("/upload", manageHandler.UploadForm)
			r.Post("/upload", manageHandler.Upload)
			r.Get("/{albumId}", manageHandler.Edit)
			r.Post("/{albumId}", manageHandler.Update)
			r.Post("/{albumId}/bestanden", manageHandler.UploadFiles)
			r.Post("/{albumId}/bestanden/hernoemen", manageHandler.RenameFile)
			r.Post("/{albumId}/bestanden/verwijderen", manageHandler.DeleteFile)
			r.Post("/{albumId}/thumbnail", manageHandler.SetThumbnail)
			r.Post("/{albumId}/publication", manageHandler.TogglePublication)
			r.Post("/{albumId}/delete", manageHandler.Delete)
		})
	})
}

// registerFormsManageRoutes is member-level but additionally requires the
// forms.manage permission (admins always pass).
func registerFormsManageRoutes(r chi.Router, d routerDeps) {
	r.Route("/formulieren/beheer", func(r chi.Router) {
		r.Use(m.RequirePermission(store.PermissionFormsManage))
		handler := forms.NewFormsManageHandler(forms.FormsManageHandlerParams{
			FormStore:     d.stores.forms,
			ActivityStore: d.stores.activity,
		})
		r.Get("/", handler.List)
		r.Get("/nieuw", handler.New)
		r.Post("/", handler.Create)
		r.Get("/{formId}", handler.Edit)
		r.Post("/{formId}", handler.Update)
		r.Post("/{formId}/delete", handler.Delete)
		r.Get("/{formId}/reacties", handler.Responses)
		r.Post("/{formId}/reacties/{submissionId}/delete", handler.DeleteSubmission)
		r.Get("/{formId}/export.csv", handler.ExportCSV)
		r.Get("/{formId}/qr.png", handler.QRCode)
	})
}

// registerWebalmanakRoutes holds the member directory and group pages.
func registerWebalmanakRoutes(r chi.Router, d routerDeps) {
	s := d.stores

	r.Route("/webalmanak", func(r chi.Router) {
		r.Route("/leden", func(r chi.Router) {
			handler := webalmanak.NewUserHandler(webalmanak.UserHandlerParams{
				UserStore:      s.users,
				GroupUserStore: s.groupUsers,
				ActivityStore:  s.activity,
				Geocoder:       d.geocoder,
			})
			r.Get("/", handler.List)
			r.Post("/", handler.Search)
			r.Get("/jaar/{jaarlaag}", handler.Jaarlaag)
			r.Get("/{userId}", handler.Show)
			r.Get("/{userId}/edit", handler.Edit)
			r.Patch("/{userId}/edit", handler.Patch)
		})

		groupHandler := webalmanak.NewGroupHandler(webalmanak.GroupHandlerParams{
			GroupStore:     s.groups,
			GroupUserStore: s.groupUsers,
			UserStore:      s.users,
			ActivityStore:  s.activity,
			Geocoder:       d.geocoder,
		})
		r.Route("/jaarclubs", func(r chi.Router) {
			r.Get("/", webalmanak.NewJaarclubsHandler(webalmanak.GetJaarclubsHandlerParams{GroupStore: s.groups}).ServeHTTP)
			r.Get("/{jaarlaag}", webalmanak.NewJaarclubsHandler(webalmanak.GetJaarclubsHandlerParams{GroupStore: s.groups}).ServeHTTP)
		})
		r.Route("/commissies", func(r chi.Router) {
			r.Get("/", webalmanak.NewCommissiesHandler(webalmanak.GetCommissiesHandlerParams{GroupStore: s.groups}).ServeHTTP)
		})
		r.Route("/{groupType}", func(r chi.Router) {
			r.Get("/", groupHandler.List)
		})
		r.Get("/groep/{groupId}", groupHandler.Show)
		r.Get("/groep/{groupId}/edit", groupHandler.Edit)
		r.Patch("/groep/{groupId}/edit", groupHandler.Update)
		r.Get("/groep/{groupId}/leden/zoeken", groupHandler.SearchUsers)
		r.Post("/groep/{groupId}/leden", groupHandler.AddMember)
		r.Patch("/groep/{groupId}/leden", groupHandler.UpdateMembers)
		r.Delete("/groep/{groupId}/leden/{userId}", groupHandler.DeleteMember)
	})
}

// registerAdminRoutes holds the admin area, split into system, content and
// people management.
func registerAdminRoutes(r chi.Router, d routerDeps) {
	s := d.stores

	r.Route("/admin", func(r chi.Router) {
		r.Use(d.auth.IsAdmin)

		r.Get("/", admin.NewAdminHandler(admin.AdminHandlerParams{
			PostStore:     s.posts,
			CommentStore:  s.comments,
			ActivityStore: s.activity,
			StatsStore:    s.stats,
		}).ServeHTTP)

		registerAdminSystemRoutes(r, d)
		registerAdminContentRoutes(r, d)
		registerAdminPeopleRoutes(r, d)
	})
}

func registerAdminSystemRoutes(r chi.Router, d routerDeps) {
	s := d.stores

	r.Route("/log", func(r chi.Router) {
		handler := admin.NewActivityHandler(admin.ActivityHandlerParams{ActivityStore: s.activity})
		r.Get("/", handler.List)
	})

	r.Post("/testmail", admin.NewTestMailHandler(admin.TestMailHandlerParams{
		Mailer:        d.mailer,
		ActivityStore: s.activity,
	}).Send)

	r.Route("/sjaarsch", func(r chi.Router) {
		handler := admin.NewSjaarschHandler(admin.SjaarschHandlerParams{
			SjaarschStore: s.sjaarsch,
			ActivityStore: s.activity,
		})
		r.Post("/reset", handler.Reset)
	})

	r.Route("/rollen", func(r chi.Router) {
		handler := admin.NewRoleHandler(admin.RoleHandlerParams{
			RoleStore:     s.roles,
			GroupStore:    s.groups,
			ActivityStore: s.activity,
		})
		r.Get("/", handler.List)
		r.Get("/nieuw", handler.New)
		r.Post("/", handler.Create)
		r.Get("/{roleId}", handler.Edit)
		r.Post("/{roleId}", handler.Update)
		r.Post("/{roleId}/delete", handler.Delete)
	})

	r.Route("/pas", func(r chi.Router) {
		handler := admin.NewBeerHandler(admin.BeerHandlerParams{
			BeerStore:     s.beer,
			GroupStore:    s.groups,
			Engine:        d.beerEngine,
			ActivityStore: s.activity,
		})
		r.Get("/", handler.Show)
		r.Post("/sync", handler.Sync)
		r.Post("/sync-day", handler.SyncDay)
		r.Get("/accounts/{accountId}/groep", handler.GroupPicker)
		r.Get("/accounts/{accountId}/groep/zoeken", handler.SearchGroups)
		r.Post("/accounts/{accountId}/groep", handler.AssignGroup)
	})
}

func registerAdminContentRoutes(r chi.Router, d routerDeps) {
	s := d.stores

	r.Route("/menu", func(r chi.Router) {
		handler := admin.NewMenuHandler(admin.MenuHandlerParams{
			MenuStore:     s.menus,
			ActivityStore: s.activity,
		})
		r.Get("/", handler.New)
		r.Post("/", handler.Create)
	})

	r.Route("/post", func(r chi.Router) {
		handler := admin.NewPostHandler(admin.PostHandlerParam{
			PostStore:     s.posts,
			ActivityStore: s.activity,
		})
		r.Get("/", handler.New)
		r.Post("/", handler.Create)
		r.Get("/{postId}", handler.Edit)
		r.Patch("/{postId}", handler.Patch)
		r.Delete("/{postId}", handler.Delete)
	})

	r.Route("/posts", func(r chi.Router) {
		handler := admin.NewPostHandler(admin.PostHandlerParam{
			PostStore:     s.posts,
			ActivityStore: s.activity,
		})
		r.Get("/", handler.List)
		r.Patch("/{postId}/status", handler.UpdateStatus)
		r.Delete("/{postId}", handler.DeleteFromList)
	})

	r.Post("/upload", admin.NewPostUploadHandler().Upload)

	r.Route("/promo", func(r chi.Router) {
		handler := admin.NewPromoHandler(admin.PromoHandlerParams{
			PromoStore:    s.promos,
			ActivityStore: s.activity,
		})
		r.Get("/", handler.New)
		r.Post("/", handler.Put)
		r.Delete("/inactive", handler.DeleteInactive)
		r.Get("/{promoId}", handler.Edit)
		r.Put("/{promoId}", handler.Put)
		r.Delete("/{promoId}", handler.Delete)
	})

	r.Route("/agenda", func(r chi.Router) {
		handler := admin.NewAgendaHandler(admin.AgendaHandlerParams{
			CalendarStore: s.calendar,
			GroupStore:    s.groups,
			ActivityStore: s.activity,
		})
		r.Get("/", handler.Index)
		r.Get("/nieuw", handler.New)
		r.Post("/", handler.Create)
		r.Get("/{eventId}", handler.Edit)
		r.Post("/{eventId}", handler.Update)
		r.Delete("/{eventId}", handler.Delete)
	})

	r.Route("/poll", func(r chi.Router) {
		handler := admin.NewPollHandler(admin.PollHandlerParams{
			PollStore:     s.polls,
			ActivityStore: s.activity,
		})
		r.Get("/", handler.New)
		r.Post("/", handler.Create)
		r.Route("/{pollId}", func(r chi.Router) {
			r.Get("/", handler.Edit)
			r.Put("/", handler.Put)
			r.Delete("/", handler.Delete)
			r.Post("/activate", handler.Activate)
		})
	})

	r.Route("/downloads", func(r chi.Router) {
		handler := downloadhandler.NewManageHandler(downloadhandler.ManageHandlerParams{
			DownloadStore: s.downloads,
			Files:         d.mediaFiles,
			ActivityStore: s.activity,
		})
		r.Get("/", handler.Index)
		r.Get("/koppen/nieuw", handler.NewSection)
		r.Post("/koppen", handler.CreateSection)
		r.Get("/koppen/{sectionId}", handler.EditSection)
		r.Post("/koppen/{sectionId}", handler.UpdateSection)
		r.Post("/koppen/{sectionId}/delete", handler.DeleteSection)
		r.Post("/koppen/{sectionId}/omhoog", handler.MoveSectionUp)
		r.Post("/koppen/{sectionId}/omlaag", handler.MoveSectionDown)
		r.Get("/koppen/{sectionId}/downloads/nieuw", handler.NewDownload)
		r.Post("/koppen/{sectionId}/downloads", handler.CreateDownload)
		r.Get("/documenten/{downloadId}", handler.EditDownload)
		r.Post("/documenten/{downloadId}", handler.UpdateDownload)
		r.Post("/documenten/{downloadId}/delete", handler.DeleteDownload)
		r.Post("/documenten/{downloadId}/omhoog", handler.MoveDownloadUp)
		r.Post("/documenten/{downloadId}/omlaag", handler.MoveDownloadDown)
	})

	r.Route("/muziek", func(r chi.Router) {
		handler := musichandler.NewManageHandler(musichandler.ManageHandlerParams{
			MusicStore:    s.music,
			Files:         d.mediaFiles,
			ActivityStore: s.activity,
		})
		r.Get("/", handler.Index)
		r.Get("/koppen/nieuw", handler.NewSection)
		r.Post("/koppen", handler.CreateSection)
		r.Get("/koppen/{sectionId}", handler.EditSection)
		r.Post("/koppen/{sectionId}", handler.UpdateSection)
		r.Post("/koppen/{sectionId}/delete", handler.DeleteSection)
		r.Post("/koppen/{sectionId}/omhoog", handler.MoveSectionUp)
		r.Post("/koppen/{sectionId}/omlaag", handler.MoveSectionDown)
		r.Get("/koppen/{sectionId}/nummers/nieuw", handler.NewTrack)
		r.Post("/koppen/{sectionId}/nummers", handler.CreateTrack)
		r.Get("/nummers/{trackId}", handler.EditTrack)
		r.Post("/nummers/{trackId}", handler.UpdateTrack)
		r.Post("/nummers/{trackId}/delete", handler.DeleteTrack)
		r.Post("/nummers/{trackId}/omhoog", handler.MoveTrackUp)
		r.Post("/nummers/{trackId}/omlaag", handler.MoveTrackDown)
	})

	r.Route("/afschrijfmap", func(r chi.Router) {
		handler := afschrijfhandler.NewHandler(afschrijfhandler.HandlerParams{
			Store:             s.afschrijf,
			ActivityStore:     s.activity,
			NotificationStore: s.notifications,
			Mailer:            d.mailer,
			AppBaseURL:        d.appBaseURL,
		})
		r.Get("/", handler.AdminIndex)
		r.Post("/reservaties/{reservationId}/goedkeuren", handler.AdminApproveReservation)
		r.Post("/reservaties/{reservationId}/afwijzen", handler.AdminRejectReservation)
		r.Post("/reservaties/{reservationId}/annuleren", handler.AdminCancelReservation)

		r.Get("/objecten", handler.AdminResources)
		r.Get("/objecten/nieuw", handler.AdminNewResource)
		r.Post("/objecten", handler.AdminCreateResource)
		r.Get("/objecten/{resourceId}", handler.AdminEditResource)
		r.Post("/objecten/{resourceId}", handler.AdminUpdateResource)
		r.Post("/objecten/{resourceId}/delete", handler.AdminDeleteResource)

		r.Get("/blokkades", handler.AdminBlocks)
		r.Get("/blokkades/nieuw", handler.AdminNewBlock)
		r.Post("/blokkades", handler.AdminCreateBlock)
		r.Post("/blokkades/{blockId}/delete", handler.AdminDeleteBlock)
		r.Post("/blokkades/{blockId}/reeks/delete", handler.AdminDeleteBlockSeries)
	})
}

func registerAdminPeopleRoutes(r chi.Router, d routerDeps) {
	s := d.stores

	r.Route("/leden", func(r chi.Router) {
		handler := admin.NewUserHandler(admin.UserHandlerParams{
			UserStore:     s.users,
			RoleStore:     s.roles,
			ActivityStore: s.activity,
			PasswordHash:  d.passwordHash,
			Geocoder:      d.geocoder,
		})
		r.Get("/", handler.List)
		r.Post("/", handler.Search)
		r.Route("/{userId}", func(r chi.Router) {
			r.Get("/", handler.Edit)
			r.Patch("/", handler.Patch)
			r.Delete("/", handler.Delete)
			r.Post("/rollen", handler.UpdateRoles)
		})
	})

	r.Route("/groepen", func(r chi.Router) {
		handler := admin.NewGroupHandler(admin.GroupHandlerParams{
			GroupStore:     s.groups,
			GroupUserStore: s.groupUsers,
			UserStore:      s.users,
			ActivityStore:  s.activity,
			Geocoder:       d.geocoder,
		})
		r.Get("/", handler.List)
		r.Post("/", handler.Create)
		r.Get("/nieuw", handler.New)
		r.Get("/{groupId}", handler.Edit)
		r.Put("/{groupId}", handler.Update)
		r.Delete("/{groupId}", handler.Delete)
		r.Get("/{groupId}/leden/zoeken", handler.SearchUsers)
		r.Post("/{groupId}/leden", handler.AddMember)
		r.Patch("/{groupId}/leden", handler.UpdateMembers)
		r.Delete("/{groupId}/leden/{userId}", handler.DeleteMember)
	})
}
