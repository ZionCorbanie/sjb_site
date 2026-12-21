package main

import (
	"net/http"

	"sjb_site/internal/handlers"
	"sjb_site/internal/handlers/admin"
	"sjb_site/internal/hash"
	m "sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"sjb_site/internal/templates"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// routerDeps carries everything the route registrations need.
type routerDeps struct {
	stores            appStores
	auth              *m.AuthMiddleware
	passwordHash      hash.PasswordHash
	sessionCookieName string
}

// newRouter builds the full route tree. Routes are grouped by access level:
// public (extern), authentication, member (lid) and admin.
func newRouter(d routerDeps) chi.Router {
	r := chi.NewRouter()
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir("./static"))))

	r.Group(func(r chi.Router) {
		r.Use(
			middleware.Logger,
			m.TextHTMLMiddleware,
			d.auth.AddUserToContext,
			m.MetricsMiddleware,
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

	r.Get("/", handlers.NewHomeHandler(&handlers.HomeHandlerParams{
		PostStore: s.posts,
		MenuStore: s.menus,
	}).ServeHTTP)

	r.Get("/about", handlers.NewAboutHandler().ServeHTTP)
	r.Get("/info", handlers.NewInfoHandler().ServeHTTP)

	r.Get("/geschiedenis", handlers.StaticPage(templates.GeschiedenisPage()))
	r.Get("/pand", handlers.StaticPage(templates.PandPage()))
	r.Get("/structuur", handlers.StaticPage(templates.StructuurPage()))
	r.Get("/jaarclubs", handlers.StaticPage(templates.JaarclubsPage()))
	r.Get("/gilden", handlers.StaticPage(templates.GildenPage()))
	r.Get("/onderverenigingen", handlers.StaticPage(templates.OnderverenigingenPage()))
	r.Get("/commissies", handlers.StaticPage(templates.CommissiesPage()))
	r.Get("/huizen", handlers.StaticPage(templates.HuizenPage()))
	r.Get("/lid-worden", handlers.StaticPage(templates.LidWordenPage()))
	r.Get("/studie-carriere", handlers.StaticPage(templates.StudieCarrierePage()))
	r.Get("/extern", handlers.StaticPage(templates.ExternPage()))
	r.Get("/oud-leden", handlers.StaticPage(templates.OudLedenPage()))
	r.Get("/contact", handlers.StaticPage(templates.ContactPage()))
	r.Get("/ruimteverhuur", handlers.StaticPage(templates.RuimteverhuurPage()))
	r.Get("/privacy", handlers.StaticPage(templates.PrivacyPage()))
	r.Get("/wachtwoord-vergeten", handlers.StaticPage(templates.WachtwoordVergetenPage()))

	r.Get("/post/{postId}", handlers.NewPostHandler(handlers.PostHandlerParams{
		PostStore: s.posts,
	}).Show)

	r.Route("/posts", func(r chi.Router) {
		handler := handlers.NewPostHandler(handlers.PostHandlerParams{PostStore: s.posts})
		r.Get("/", handler.List)
	})

	r.Get("/menu/{menuId}", handlers.NewMenuHandler(handlers.MenuHandlerParams{MenuStore: s.menus}).Day)
	r.Get("/eettafel", handlers.NewMenuHandler(handlers.MenuHandlerParams{MenuStore: s.menus}).Eettafel)
	r.Get("/eettafel/{pageId}", handlers.NewMenuHandler(handlers.MenuHandlerParams{MenuStore: s.menus}).Week)

	publicFormHandler := handlers.NewFormHandler(handlers.FormHandlerParams{FormStore: s.forms})
	r.Get("/formulieren/{token}", publicFormHandler.Show)
	r.Post("/formulieren/{token}", publicFormHandler.Submit)
}

// registerAuthRoutes holds login, logout and registration.
func registerAuthRoutes(r chi.Router, d routerDeps) {
	r.Route("/register", func(r chi.Router) {
		handler := handlers.NewRegisterHandler(handlers.RegisterHandlerParams{UserStore: d.stores.users})
		r.Get("/", handler.Show)
		r.Post("/", handler.Register)
	})

	loginHandler := handlers.NewLoginHandler(handlers.LoginHandlerParams{
		UserStore:         d.stores.users,
		SessionStore:      d.stores.sessions,
		PasswordHash:      d.passwordHash,
		SessionCookieName: d.sessionCookieName,
	})
	r.Get("/login", loginHandler.Show)
	r.Post("/login", loginHandler.Login)
	r.Post("/logout", loginHandler.Logout)
}

// registerMemberRoutes holds everything that requires a logged-in member.
func registerMemberRoutes(r chi.Router, d routerDeps) {
	s := d.stores

	r.Group(func(r chi.Router) {
		r.Use(d.auth.LoggedIn)

		r.Route("/comments/{postId}", func(r chi.Router) {
			handler := handlers.NewCommentHandler(handlers.CommentHandlerParams{
				CommentStore:  s.comments,
				ActivityStore: s.activity,
			})
			r.Get("/", handler.List)
			r.Post("/", handler.Create)
			r.Delete("/{commentId}", handler.Delete)
		})

		r.Route("/poll", func(r chi.Router) {
			handler := handlers.NewPollHandler(handlers.PollHandlerParams{PollStore: s.polls})
			r.Get("/", handler.Show)
			r.Route("/{pollId}", func(r chi.Router) {
				r.Post("/", handler.Vote)
				r.Delete("/", handler.RemoveVote)
			})
		})

		r.Route("/promo", func(r chi.Router) {
			handler := handlers.NewPromoHandler(handlers.PromoHandlerParams{PromoStore: s.promos})
			r.Get("/", handler.Show)
			r.Get("/{promoId}", handler.Popup)
		})

		r.Get("/sjaarsch", handlers.NewSjaarschHandler(handlers.SjaarschHandlerParams{SjaarschStore: s.sjaarsch}).Show)

		registerFormsManageRoutes(r, d)

		r.Route("/leden", func(r chi.Router) {
			r.Get("/", handlers.StaticPage(templates.MemberHubPage()))
			r.Get("/help", handlers.StaticPage(templates.MemberHelpPage()))
			r.Get("/tradities", handlers.StaticPage(templates.MemberTraditiesPage()))
			r.Get("/downloads", handlers.StaticPage(templates.MemberDownloadsPage()))
			r.Get("/afschrijfmap", handlers.StaticPage(templates.MemberAfschrijfmapPage()))
			r.Get("/beer-en-pas", handlers.StaticPage(templates.MemberBeerEnPasPage()))
			r.Get("/webshop", handlers.StaticPage(templates.MemberWebshopPage()))
			r.Get("/bromtol", handlers.StaticPage(templates.MemberBromtolPage()))
		})

		r.Route("/agenda", func(r chi.Router) {
			handler := handlers.NewCalendarHandler(handlers.CalendarHandlerParams{CalendarStore: s.calendar})
			r.Get("/", handler.Show)
			r.Get("/{day}", handler.Day)
			r.Get("/{eventId}/popup", handler.Popup)
		})

		registerWebalmanakRoutes(r, d)
	})
}

// registerFormsManageRoutes is member-level but additionally requires the
// forms.manage permission (admins always pass).
func registerFormsManageRoutes(r chi.Router, d routerDeps) {
	r.Route("/formulieren/beheer", func(r chi.Router) {
		r.Use(m.RequirePermission(store.PermissionFormsManage))
		handler := handlers.NewFormsManageHandler(handlers.FormsManageHandlerParams{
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
			handler := handlers.NewUserHandler(handlers.UserHandlerParams{
				UserStore:      s.users,
				GroupUserStore: s.groupUsers,
				ActivityStore:  s.activity,
			})
			r.Get("/", handler.List)
			r.Post("/", handler.Search)
			r.Get("/jaar/{jaarlaag}", handler.Jaarlaag)
			r.Get("/{userId}", handler.Show)
			r.Get("/{userId}/edit", handler.Edit)
			r.Patch("/{userId}/edit", handler.Patch)
		})

		groupHandler := handlers.NewGroupHandler(handlers.GroupHandlerParams{
			GroupStore:     s.groups,
			GroupUserStore: s.groupUsers,
			UserStore:      s.users,
			ActivityStore:  s.activity,
		})
		r.Route("/jaarclubs", func(r chi.Router) {
			r.Get("/", handlers.NewJaarclubsHandler(handlers.GetJaarclubsHandlerParams{GroupStore: s.groups}).ServeHTTP)
			r.Get("/{jaarlaag}", handlers.NewJaarclubsHandler(handlers.GetJaarclubsHandlerParams{GroupStore: s.groups}).ServeHTTP)
		})
		r.Route("/commissies", func(r chi.Router) {
			r.Get("/", handlers.NewCommissiesHandler(handlers.GetCommissiesHandlerParams{GroupStore: s.groups}).ServeHTTP)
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
}

func registerAdminPeopleRoutes(r chi.Router, d routerDeps) {
	s := d.stores

	r.Route("/leden", func(r chi.Router) {
		handler := admin.NewUserHandler(admin.UserHandlerParams{
			UserStore:     s.users,
			RoleStore:     s.roles,
			ActivityStore: s.activity,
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
