package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const maxBodyBytes = 8192

var idempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,80}$`)

type actor struct{ id, role string }

var demoTokens = map[string]actor{
	"learner-a-token": {id: "learner-a", role: "learner"},
	"learner-b-token": {id: "learner-b", role: "learner"},
	"operator-token":  {id: "operator-01", role: "operator"},
}

func newRouter(db *gorm.DB) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery(), noStore(), requestContext(), requestLog())
	router.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok", "mode": "synthetic-local"}) })
	router.POST("/v1/tickets", authenticate("learner"), createTicket(db))
	router.GET("/v1/tickets", authenticate("learner"), listTickets(db))
	router.GET("/v1/tickets/:id", authenticate("learner"), getTicket(db))
	router.GET("/v1/tickets/:id/audit", authenticate("learner"), getAudit(db))
	router.GET("/v1/review-queue", authenticate("operator"), reviewQueue(db))
	router.POST("/v1/tickets/:id/review", authenticate("operator"), reviewTicket(db))
	return router
}

func requestContext() gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

func requestLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		started := time.Now()
		c.Next()
		// Route templates avoid logging ticket IDs, tokens, or request bodies.
		slog.Info("http request", "method", c.Request.Method, "route", c.FullPath(),
			"status", c.Writer.Status(), "duration_ms", time.Since(started).Milliseconds())
	}
}

func noStore() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}

func authenticate(requiredRole string) gin.HandlerFunc {
	return func(c *gin.Context) {
		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			c.Header("WWW-Authenticate", "Bearer")
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		who, ok := demoTokens[parts[1]]
		if !ok {
			c.Header("WWW-Authenticate", "Bearer")
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		if who.role != requiredRole {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
		c.Set("actor", who)
		c.Next()
	}
}

func currentActor(c *gin.Context) actor {
	value, _ := c.Get("actor")
	return value.(actor)
}

func decodeJSON(c *gin.Context, target any) bool {
	mediaType, _, mediaErr := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if mediaErr != nil || !strings.EqualFold(mediaType, "application/json") {
		_, _ = io.Copy(io.Discard, io.LimitReader(c.Request.Body, maxBodyBytes+1))
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "content_type_must_be_application_json"})
		return false
	}
	body := http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request_too_large"})
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_json"})
		}
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "request_must_contain_one_json_object"})
		return false
	}
	return true
}

func createTicket(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		requestDB := db.WithContext(c.Request.Context())
		var input ticketInput
		if !decodeJSON(c, &input) {
			return
		}
		if !input.normalizeAndValidate() {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_ticket"})
			return
		}
		key := c.GetHeader("Idempotency-Key")
		if !idempotencyKeyPattern.MatchString(key) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_idempotency_key"})
			return
		}
		who := currentActor(c)
		ticket, replay, err := createOrReplayTicket(requestDB, who.id, key, input, time.Now().UTC())
		if errors.Is(err, errConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "idempotency_key_reused"})
			return
		}
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
			return
		}
		status := http.StatusCreated
		if replay {
			status = http.StatusOK
		}
		c.JSON(status, ticket)
	}
}

func listTickets(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		requestDB := db.WithContext(c.Request.Context())
		tickets, err := listTicketsForOwner(requestDB, currentActor(c).id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
			return
		}
		c.JSON(http.StatusOK, tickets)
	}
}

func getTicket(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		requestDB := db.WithContext(c.Request.Context())
		ticket, err := findTicketForOwner(requestDB, c.Param("id"), currentActor(c).id)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(http.StatusNotFound, gin.H{"error": "ticket_not_found"})
			} else {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
			}
			return
		}
		c.JSON(http.StatusOK, ticket)
	}
}

func reviewQueue(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		requestDB := db.WithContext(c.Request.Context())
		var tickets []Ticket
		if err := requestDB.Where("status = ?", "open").Order("created_at, id").Limit(100).Find(&tickets).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
			return
		}
		c.JSON(http.StatusOK, tickets)
	}
}

func getAudit(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		requestDB := db.WithContext(c.Request.Context())
		events, err := listAuditEventsForOwner(requestDB, c.Param("id"), currentActor(c).id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
			return
		}
		c.JSON(http.StatusOK, events)
	}
}

func reviewTicket(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		requestDB := db.WithContext(c.Request.Context())
		var input reviewInput
		if !decodeJSON(c, &input) {
			return
		}
		input.Decision = strings.TrimSpace(input.Decision)
		input.Reason = strings.TrimSpace(input.Reason)
		if (input.Decision != "needs_information" && input.Decision != "resolved") || utf8.RuneCountInString(input.Reason) < 3 ||
			utf8.RuneCountInString(input.Reason) > 500 || input.ExpectedVersion < 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_review"})
			return
		}
		updated, err := reviewTicketTransaction(requestDB, c.Param("id"), currentActor(c).id, input, time.Now().UTC())
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(http.StatusNotFound, gin.H{"error": "ticket_not_found"})
			} else if errors.Is(err, errConflict) {
				c.JSON(http.StatusConflict, gin.H{"error": "ticket_changed_or_already_reviewed"})
			} else {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
			}
			return
		}
		c.JSON(http.StatusOK, updated)
	}
}
