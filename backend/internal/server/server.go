package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/remotex/remotex/backend/internal/audit"
	"github.com/remotex/remotex/backend/internal/auth"
	"github.com/remotex/remotex/backend/internal/config"
	"github.com/remotex/remotex/backend/internal/devices"
	"github.com/remotex/remotex/backend/internal/httpx"
	"github.com/remotex/remotex/backend/internal/mail"
	"github.com/remotex/remotex/backend/internal/orgs"
	"github.com/remotex/remotex/backend/internal/signaling"
	"github.com/remotex/remotex/backend/internal/users"
)

func Build(cfg config.Config, pool *pgxpool.Pool, rdb *redis.Client, log *slog.Logger) http.Handler {
	// 1. Initialize Repositories
	usersRepo := users.NewRepo(pool)
	orgsRepo := orgs.NewRepo(pool)
	devRepo := devices.NewRepo(pool)

	// 2. Initialize Core Services
	auditLog := audit.New(pool, log)
	mailer := &mail.LogMailer{Log: log}

	// 3. Initialize Auth & JWT (MUST be before signaling)
	jwtIssuer := auth.NewJWTIssuer(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience, cfg.AccessTTL)
	authSvc := auth.NewService(pool, usersRepo, jwtIssuer, auditLog, mailer,
		cfg.AccessTTL, cfg.RefreshTTL, cfg.VerifyTTL, cfg.ResetTTL, cfg.PublicBaseURL)
	authHandler := auth.NewHandler(authSvc, log)

	// 4. Initialize Domain Handlers
	orgSvc := orgs.NewService(orgsRepo, auditLog)
	orgHandler := orgs.NewHandler(orgSvc)

	devSvc := devices.NewService(devRepo, auditLog)
	devHandler := devices.NewHandler(devSvc)

	// 5. Initialize Signaling (Depends on jwtIssuer & devRepo)
	sigHub := signaling.NewHub(log)
	go sigHub.Run(context.Background())
	sigHandler := signaling.NewHandler(sigHub, jwtIssuer, devRepo, log)

	// 6. Setup Router
	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Use(httpx.ClientIP)
	r.Use(httpx.Recoverer(log))
	r.Use(httpx.Logger(log))
	r.Use(httpx.CORS(cfg.CORSOrigin))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.OK(w, "ok", map[string]string{"status": "healthy"})
	})
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			httpx.Fail(w, http.StatusServiceUnavailable, "DB_UNAVAILABLE", "Database unreachable")
			return
		}
		if err := rdb.Ping(ctx).Err(); err != nil {
			httpx.Fail(w, http.StatusServiceUnavailable, "REDIS_UNAVAILABLE", "Cache unreachable")
			return
		}
		httpx.OK(w, "ready", map[string]string{"status": "ready"})
	})

	r.Route("/api/v1", func(r chi.Router) {
		// --- AUTH ROUTES ---
		r.Route("/auth", func(r chi.Router) {
			r.Group(func(r chi.Router) {
				r.Use(httpx.RateLimit(rdb, "auth", cfg.RateLimitAuth, cfg.RateLimitWin))
				r.Post("/register", authHandler.Register)
				r.Post("/login", authHandler.Login)
				r.Post("/refresh", authHandler.Refresh)
				r.Post("/forgot-password", authHandler.Forgot)
				r.Post("/reset-password", authHandler.Reset)
				r.Post("/verify-email", authHandler.VerifyEmail)
			})
			r.Group(func(r chi.Router) {
				r.Use(auth.AuthMiddleware(jwtIssuer))
				r.Get("/me", authHandler.Me)
				r.Post("/logout", authHandler.Logout)
			})
		})

		// --- ORGANIZATION ROUTES ---
		r.Route("/organizations", func(r chi.Router) {
			r.Use(auth.AuthMiddleware(jwtIssuer))
			r.Get("/", orgHandler.List)
			r.Post("/", orgHandler.Create)
			r.Route("/{id}", func(r chi.Router) {
				r.Get("/", orgHandler.Get)
				r.Patch("/", orgHandler.Update)
				r.Delete("/", orgHandler.Delete)
				r.Get("/members", orgHandler.Members)
				r.Post("/members", orgHandler.AddMember)
				r.Delete("/members/{userId}", orgHandler.RemoveMember)
			})
		})

		// --- DEVICE ROUTES ---
		r.Route("/devices", func(r chi.Router) {
			r.Use(auth.AuthMiddleware(jwtIssuer))
			r.Post("/enroll", devHandler.Enroll)
			r.Get("/", devHandler.List)
			r.Post("/{id}/heartbeat", devHandler.Heartbeat)
			r.Post("/{id}/revoke", devHandler.Revoke)
		})

		// --- SIGNALING ROUTE ---
		r.Get("/signal", sigHandler.ServeWS)
	})

	return r
}
