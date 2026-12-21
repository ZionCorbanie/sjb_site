package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sjb_site/internal/config"
	"sjb_site/internal/handlers"
	"sjb_site/internal/handlers/admin"
	"sjb_site/internal/hash/passwordhash"
	"sjb_site/internal/store"
	database "sjb_site/internal/store/db"
	"sjb_site/internal/store/dbstore"
	"sjb_site/internal/templates"
	"syscall"
	"time"

	m "sjb_site/internal/middleware"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

/*
* Set to production at build time
* used to determine what assets to load
 */

func init() {
	os.Setenv("env", os.Getenv("ENVIRONMENT"))
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	r := chi.NewRouter()
	go startMetricsServer()

	cfg := config.MustLoadConfig()

	db := database.MustOpen(cfg.DatabaseName)
	passwordhash := passwordhash.NewHPasswordHash()

	if os.Getenv("ENVIRONMENT") == "development" {
		if err := database.SeedDev(db, passwordhash); err != nil {
			logger.Error("Failed to seed development database", slog.Any("err", err))
		}
	}

	userStore := dbstore.NewUserStore(
		dbstore.NewUserStoreParams{
			DB:           db,
			PasswordHash: passwordhash,
		},
	)

	groupStore := dbstore.NewGroupStore(
		dbstore.NewGroupStoreParams{
			DB: db,
		},
	)

	groupUserStore := dbstore.NewGroupUserStore(
		dbstore.NewGroupUserStoreParams{
			DB: db,
		},
	)

	sessionStore := dbstore.NewSessionStore(
		dbstore.NewSessionStoreParams{
			DB: db,
		},
	)

	menuStore := dbstore.NewMenuStore(
		dbstore.NewMenuStoreParams{
			DB: db,
		},
	)

	postStore := dbstore.NewPostStore(
		dbstore.NewPostStoreParams{
			DB: db,
		},
	)

	commentStore := dbstore.NewCommentStore(
		dbstore.NewCommentStoreParams{
			DB: db,
		},
	)

	pollStore := dbstore.NewPollStore(
		dbstore.NewPollStoreParams{
			DB: db,
		},
	)

	calendarStore := dbstore.NewCalendarStore(
		dbstore.NewCalendarStoreParams{
			DB: db,
		},
	)

	promoStore := dbstore.NewPromoStore(
		dbstore.NewPromoStoreParams{
			DB: db,
		},
	)

	activityStore := dbstore.NewActivityStore(
		dbstore.ActivityStoreParams{
			DB: db,
		},
	)

	sjaarschStore := dbstore.NewSjaarschStore(
		dbstore.SjaarschStoreParams{
			DB: db,
		},
	)

	statsStore := dbstore.NewStatsStore(
		dbstore.StatsStoreParams{
			DB: db,
		},
	)

	formStore := dbstore.NewFormStore(
		dbstore.FormStoreParams{
			DB: db,
		},
	)

	roleStore := dbstore.NewRoleStore(
		dbstore.RoleStoreParams{
			DB: db,
		},
	)

	fileServer := http.FileServer(http.Dir("./static"))
	r.Handle("/static/*", http.StripPrefix("/static/", fileServer))

	authMiddleware := m.NewAuthMiddleware(sessionStore, cfg.SessionCookieName, roleStore)

	r.Group(func(r chi.Router) {
		r.Use(
			middleware.Logger,
			m.TextHTMLMiddleware,
			// m.CSPMiddleware,
			authMiddleware.AddUserToContext,
			m.MetricsMiddleware,
		)

		r.NotFound(handlers.NewNotFoundHandler().ServeHTTP)

		r.Get("/", handlers.NewHomeHandler(&handlers.HomeHandlerParams{
			PostStore: postStore,
			MenuStore: menuStore,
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
			PostStore: postStore,
		}).Show)

		r.Route("/posts", func(r chi.Router) {
			handler := handlers.NewPostHandler(handlers.PostHandlerParams{
				PostStore: postStore,
			})

			r.Get("/", handler.List)
			//r.Get("/{page}", handler.List)
		})

		r.Get("/menu/{menuId}", handlers.NewMenuHandler(handlers.MenuHandlerParams{
			MenuStore: menuStore,
		}).Day)

		r.Get("/eettafel", handlers.NewMenuHandler(handlers.MenuHandlerParams{
			MenuStore: menuStore,
		}).Eettafel)
		r.Get("/eettafel/{pageId}", handlers.NewMenuHandler(handlers.MenuHandlerParams{
			MenuStore: menuStore,
		}).Week)

		//Need to be logged in to access these routes
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware.LoggedIn)

			r.Route("/comments/{postId}", func(r chi.Router) {
				handler := handlers.NewCommentHandler(handlers.CommentHandlerParams{
					CommentStore:  commentStore,
					ActivityStore: activityStore,
				})
				r.Get("/", handler.List)
				r.Post("/", handler.Create)
				r.Delete("/{commentId}", handler.Delete)
			})

			r.Route("/poll", func(r chi.Router) {
				handler := handlers.NewPollHandler(handlers.PollHandlerParams{
					PollStore: pollStore,
				})
				r.Get("/", handler.Show)

				r.Route("/{pollId}", func(r chi.Router) {
					r.Post("/", handler.Vote)
					r.Delete("/", handler.RemoveVote)
				})
			})

			r.Route("/promo", func(r chi.Router) {
				handler := handlers.NewPromoHandler(handlers.PromoHandlerParams{
					PromoStore: promoStore,
				})
				r.Get("/", handler.Show)
				r.Get("/{promoId}", handler.Popup)
			})

			r.Get("/sjaarsch", handlers.NewSjaarschHandler(handlers.SjaarschHandlerParams{
				SjaarschStore: sjaarschStore,
			}).Show)

			r.Route("/formulieren/beheer", func(r chi.Router) {
				r.Use(m.RequirePermission(store.PermissionFormsManage))
				handler := handlers.NewFormsManageHandler(handlers.FormsManageHandlerParams{
					FormStore:     formStore,
					ActivityStore: activityStore,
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
				handler := handlers.NewCalendarHandler(handlers.CalendarHandlerParams{
					CalendarStore: calendarStore,
				})
				r.Get("/", handler.Show)
				r.Get("/{day}", handler.Day)
				r.Get("/{eventId}/popup", handler.Popup)
			})

			r.Route("/webalmanak", func(r chi.Router) {
				r.Route("/leden", func(r chi.Router) {
					handler := handlers.NewUserHandler(handlers.UserHandlerParams{
						UserStore:      userStore,
						GroupUserStore: groupUserStore,
						ActivityStore:  activityStore,
					})
					r.Get("/", handler.List)
					r.Post("/", handler.Search)
					r.Get("/jaar/{jaarlaag}", handler.Jaarlaag)

					r.Get("/{userId}", handler.Show)
					r.Get("/{userId}/edit", handler.Edit)
					r.Patch("/{userId}/edit", handler.Patch)
				})

				handler := handlers.NewGroupHandler(handlers.GroupHandlerParams{
					GroupStore:     groupStore,
					GroupUserStore: groupUserStore,
					UserStore:      userStore,
					ActivityStore:  activityStore,
				})
				r.Route("/jaarclubs", func(r chi.Router) {
					r.Get("/", handlers.NewJaarclubsHandler(handlers.GetJaarclubsHandlerParams{
						GroupStore: groupStore,
					}).ServeHTTP)
					r.Get("/{jaarlaag}", handlers.NewJaarclubsHandler(handlers.GetJaarclubsHandlerParams{
						GroupStore: groupStore,
					}).ServeHTTP)
				})
				r.Route("/commissies", func(r chi.Router) {
					r.Get("/", handlers.NewCommissiesHandler(handlers.GetCommissiesHandlerParams{
						GroupStore: groupStore,
					}).ServeHTTP)
				})
				r.Route("/{groupType}", func(r chi.Router) {
					r.Get("/", handler.List)
				})
				r.Get("/groep/{groupId}", handler.Show)
				r.Get("/groep/{groupId}/edit", handler.Edit)
				r.Patch("/groep/{groupId}/edit", handler.Update)
				r.Get("/groep/{groupId}/leden/zoeken", handler.SearchUsers)
				r.Post("/groep/{groupId}/leden", handler.AddMember)
				r.Patch("/groep/{groupId}/leden", handler.UpdateMembers)
				r.Delete("/groep/{groupId}/leden/{userId}", handler.DeleteMember)
			})
		})

		publicFormHandler := handlers.NewFormHandler(handlers.FormHandlerParams{FormStore: formStore})
		r.Get("/formulieren/{token}", publicFormHandler.Show)
		r.Post("/formulieren/{token}", publicFormHandler.Submit)

		r.Route("/admin", func(r chi.Router) {
			r.Use(authMiddleware.IsAdmin)
			r.Get("/", admin.NewAdminHandler(admin.AdminHandlerParams{
				PostStore:     postStore,
				CommentStore:  commentStore,
				ActivityStore: activityStore,
				StatsStore:    statsStore,
			}).ServeHTTP)

			r.Route("/log", func(r chi.Router) {
				handler := admin.NewActivityHandler(admin.ActivityHandlerParams{
					ActivityStore: activityStore,
				})
				r.Get("/", handler.List)
			})

			r.Route("/sjaarsch", func(r chi.Router) {
				handler := admin.NewSjaarschHandler(admin.SjaarschHandlerParams{
					SjaarschStore: sjaarschStore,
					ActivityStore: activityStore,
				})
				r.Post("/reset", handler.Reset)
			})

			r.Route("/rollen", func(r chi.Router) {
				handler := admin.NewRoleHandler(admin.RoleHandlerParams{
					RoleStore:     roleStore,
					GroupStore:    groupStore,
					ActivityStore: activityStore,
				})
				r.Get("/", handler.List)
				r.Get("/nieuw", handler.New)
				r.Post("/", handler.Create)
				r.Get("/{roleId}", handler.Edit)
				r.Post("/{roleId}", handler.Update)
				r.Post("/{roleId}/delete", handler.Delete)
			})

			r.Route("/menu", func(r chi.Router) {
				handler := admin.NewMenuHandler(admin.MenuHandlerParams{
					MenuStore:     menuStore,
					ActivityStore: activityStore,
				})
				r.Get("/", handler.New)
				r.Post("/", handler.Create)
			})

			r.Route("/post", func(r chi.Router) {
				handler := admin.NewPostHandler(admin.PostHandlerParam{
					PostStore:     postStore,
					ActivityStore: activityStore,
				})
				r.Get("/", handler.New)
				r.Post("/", handler.Create)
				r.Get("/{postId}", handler.Edit)
				r.Patch("/{postId}", handler.Patch)
				r.Delete("/{postId}", handler.Delete)
			})

			r.Route("/posts", func(r chi.Router) {
				handler := admin.NewPostHandler(admin.PostHandlerParam{
					PostStore:     postStore,
					ActivityStore: activityStore,
				})
				r.Get("/", handler.List)
				r.Patch("/{postId}/status", handler.UpdateStatus)
				r.Delete("/{postId}", handler.DeleteFromList)
			})

			r.Post("/upload", admin.NewPostUploadHandler().Upload)
			r.Route("/promo", func(r chi.Router) {
				handler := admin.NewPromoHandler(admin.PromoHandlerParams{
					PromoStore:    promoStore,
					ActivityStore: activityStore,
				})
				r.Get("/", handler.New)
				r.Post("/", handler.Put) //Same logic as put
				r.Delete("/inactive", handler.DeleteInactive)

				r.Get("/{promoId}", handler.Edit)
				r.Put("/{promoId}", handler.Put)
				r.Delete("/{promoId}", handler.Delete)
			})
			r.Route("/leden", func(r chi.Router) {
				handler := admin.NewUserHandler(admin.UserHandlerParams{
					UserStore:     userStore,
					RoleStore:     roleStore,
					ActivityStore: activityStore,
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
			r.Route("/poll", func(r chi.Router) {
				handler := admin.NewPollHandler(admin.PollHandlerParams{
					PollStore:     pollStore,
					ActivityStore: activityStore,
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
			r.Route("/groepen", func(r chi.Router) {
				handler := admin.NewGroupHandler(admin.GroupHandlerParams{
					GroupStore:     groupStore,
					GroupUserStore: groupUserStore,
					UserStore:      userStore,
					ActivityStore:  activityStore,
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
		})

		r.Route("/register", func(r chi.Router) {
			handler := handlers.NewRegisterHandler(handlers.RegisterHandlerParams{
				UserStore: userStore,
			})
			r.Get("/", handler.Show)
			r.Post("/", handler.Register)
		})

		handler := handlers.NewLoginHandler(handlers.LoginHandlerParams{
			UserStore:         userStore,
			SessionStore:      sessionStore,
			PasswordHash:      passwordhash,
			SessionCookieName: cfg.SessionCookieName,
		})
		r.Get("/login", handler.Show)
		r.Post("/login", handler.Login)
		r.Post("/logout", handler.Logout)
	})

	killSig := make(chan os.Signal, 1)

	signal.Notify(killSig, os.Interrupt, syscall.SIGTERM)

	srv := &http.Server{
		Addr:    cfg.Port,
		Handler: r,
	}

	go func() {
		err := srv.ListenAndServe()

		if errors.Is(err, http.ErrServerClosed) {
			logger.Info("Server shutdown complete")
		} else if err != nil {
			logger.Error("Server error", slog.Any("err", err))
			os.Exit(1)
		}
	}()

	logger.Info("Server started", slog.String("port", cfg.Port), slog.String("env", os.Getenv("env")))
	<-killSig

	logger.Info("Shutting down server")

	// Create a context with a timeout for shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Attempt to gracefully shut down the server
	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("Server shutdown failed", slog.Any("err", err))
		os.Exit(1)
	}

	logger.Info("Server shutdown complete")
}

func startMetricsServer() {

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())

	addr := ":9091"
	fmt.Printf("Metrics server listening on %s\n", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		fmt.Printf("Metrics server failed: %v\n", err)
	}
}
