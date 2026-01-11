package main

import (
	"context"
	"hiragana-katakana-app/config"
	"hiragana-katakana-app/handlers"
	"hiragana-katakana-app/middleware"
	"hiragana-katakana-app/services"
	"hiragana-katakana-app/utils"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gorilla/mux"
	"github.com/joho/godotenv"
	"github.com/rs/cors"
	"go.uber.org/zap"
)

func main() {
	if err := godotenv.Load(); err != nil {
		utils.LogWarning("No .env file found, using default configuration")
	}

	config.InitDB()
	defer config.CloseDB()

	go services.StartBackgroundTasks()

	r := mux.NewRouter()
	r.Use(utils.RequestLogger)

	// Public routes (4 endpoints)
	r.HandleFunc("/api/auth/register", handlers.Register).Methods("POST")
	r.HandleFunc("/api/auth/login", handlers.Login).Methods("POST")
	r.HandleFunc("/api/auth/refresh", handlers.RefreshToken).Methods("POST")
	r.HandleFunc("/api/auth/logout", handlers.Logout).Methods("POST")

	// Protected routes - Student (8 endpoints + file serving)
	student := r.PathPrefix("/api/student").Subrouter()
	student.Use(middleware.AuthMiddleware, middleware.RoleMiddleware("student", "contributor", "moderator"))
	student.HandleFunc("/characters", handlers.GetCharacters).Methods("GET")
	student.HandleFunc("/quiz/{level}", handlers.GetQuiz).Methods("GET")
	student.HandleFunc("/quiz/submit", handlers.SubmitQuiz).Methods("POST")
	student.HandleFunc("/leaderboard", handlers.GetLeaderboard).Methods("GET")
	student.HandleFunc("/quiz-sets-info", handlers.GetQuizSetsInfo).Methods("GET")
	student.HandleFunc("/hearts", handlers.GetStudentHearts).Methods("GET")
	student.HandleFunc("/progress", handlers.GetStudentProgress).Methods("GET")
	student.HandleFunc("/avatar", handlers.UploadUserAvatar).Methods("POST")
	student.HandleFunc("/avatar", handlers.DeleteUserAvatar).Methods("DELETE")
	student.HandleFunc("/avatar", handlers.GetCurrentUserAvatar).Methods("GET")

	// Protected routes - Contributor (10+ endpoints)
	contributor := r.PathPrefix("/api/contributor").Subrouter()
	contributor.Use(middleware.AuthMiddleware, middleware.RoleMiddleware("contributor", "moderator"))

	contributor.HandleFunc("/quiz-sets", handlers.GetContributorQuizSets).Methods("GET")
	contributor.HandleFunc("/quiz-sets", handlers.CreateQuizSet).Methods("POST")
	contributor.HandleFunc("/quiz-sets/{id}", handlers.GetQuizSetDetails).Methods("GET")
	contributor.HandleFunc("/quiz-sets/{id}", handlers.DeleteQuizSet).Methods("DELETE")
	contributor.HandleFunc("/quiz-sets/{id}/submit", handlers.SubmitQuizSetForApproval).Methods("POST")

	contributor.HandleFunc("/questions", handlers.GetContributorQuestions).Methods("GET")
	contributor.HandleFunc("/questions", handlers.CreateQuestion).Methods("POST")
	contributor.HandleFunc("/questions/{id}", handlers.UpdateQuestion).Methods("PUT")
	contributor.HandleFunc("/questions/{id}", handlers.DeleteQuestion).Methods("DELETE")
	contributor.HandleFunc("/questions/submit/{id}", handlers.SubmitQuestionForApproval).Methods("POST")

	contributor.HandleFunc("/questions/{id}/image", handlers.UploadQuestionImage).Methods("POST")

	// Protected routes - Moderator (9+ endpoints with advanced features)
	moderator := r.PathPrefix("/api/moderator").Subrouter()
	moderator.Use(middleware.AuthMiddleware, middleware.RoleMiddleware("moderator"))

	moderator.HandleFunc("/users", handlers.GetAllUsers).Methods("GET")
	moderator.HandleFunc("/users/{id}", handlers.UpdateUser).Methods("PUT")
	moderator.HandleFunc("/users/{id}", handlers.DeleteUser).Methods("DELETE")

	moderator.HandleFunc("/quiz-sets/pending", handlers.GetPendingQuizSets).Methods("GET")
	moderator.HandleFunc("/quiz-sets/{id}", handlers.GetPendingQuizSetDetails).Methods("GET")
	moderator.HandleFunc("/quiz-sets/{id}/approve", handlers.ApproveQuizSet).Methods("POST")
	moderator.HandleFunc("/quiz-sets/{id}/reject", handlers.RejectQuizSet).Methods("POST")

	moderator.HandleFunc("/questions/pending", handlers.GetPendingQuestions).Methods("GET")
	moderator.HandleFunc("/questions/{id}/approve", handlers.ApproveQuestion).Methods("POST")
	moderator.HandleFunc("/questions/{id}/reject", handlers.RejectQuestion).Methods("POST")

	moderator.HandleFunc("/leaderboard/reset/{level}", handlers.ResetLeaderboardByLevel).Methods("POST")

	// NEW: ETL & Analytics Routes (NOMOR 7)
	moderator.HandleFunc("/etl/run-full", handlers.RunETLProcess).Methods("POST")
	moderator.HandleFunc("/etl/quiz-performance", handlers.RunETLQuizPerformance).Methods("POST")
	moderator.HandleFunc("/analytics/dwh-stats", handlers.GetDataWarehouseStats).Methods("GET")
	moderator.HandleFunc("/analytics/summary", handlers.GetAnalyticsSummary).Methods("GET")
	moderator.HandleFunc("/analytics/student", handlers.GetStudentAnalytics).Methods("GET")

	// File serving endpoints
	r.HandleFunc("/api/files/avatar/{filename}", handlers.DownloadUserAvatar).Methods("GET")
	r.HandleFunc("/api/files/question/{filename}", handlers.ServeQuestionImage).Methods("GET")

	// CORS configuration
	corsHandler := cors.New(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Content-Type", "Authorization"},
		AllowCredentials: true,
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	utils.Logger.Info("🚀 Server starting",
		zap.String("port", port),
		zap.String("environment", os.Getenv("ENV")),
	)
	utils.Logger.Info("📊 Total Endpoints: 35+")
	utils.Logger.Info("🔐 Authentication: JWT + Refresh Token")
	utils.Logger.Info("🎯 RBAC: Student, Contributor, Moderator")
	utils.Logger.Info("📁 File Upload: Avatar & Question Images")
	utils.Logger.Info("🔍 Advanced Features: Pagination, Filtering, Sorting, Search")
	utils.Logger.Info("📊 NEW: ETL & Data Warehouse Analytics")
	utils.Logger.Info("==================================================")

	fs := http.FileServer(http.Dir("./frontend"))
	r.PathPrefix("/").Handler(http.StripPrefix("/", fs))
	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      corsHandler.Handler(r),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM, syscall.SIGINT)

	go func() {
		utils.Logger.Info("✅ Server is ready to handle requests",
			zap.String("address", "http://localhost:"+port),
		)

		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			utils.Logger.Fatal("❌ Server failed to start", zap.Error(err))
		}
	}()

	<-quit
	utils.Logger.Info("🛑 Server is shutting down gracefully...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		utils.Logger.Error("⚠️ Server forced to shutdown", zap.Error(err))
	}

	utils.Logger.Info("✅ Server exited gracefully")
	utils.Logger.Info("==================================================")
	utils.Logger.Info("👋 Thank you for using Hiragana Katakana App!")
}
