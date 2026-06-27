package handlers

import (
	"chatapp/internal/auth"
	"chatapp/internal/repository"
	"chatapp/internal/storage"
	"chatapp/internal/ws"
)

// Handler holds the dependencies shared by all HTTP handlers.
type Handler struct {
	repo      *repository.Repository
	tm        *auth.TokenManager
	gcs       *storage.GCS
	hub       *ws.Hub
	backplane *ws.Backplane
}

func New(repo *repository.Repository, tm *auth.TokenManager, gcs *storage.GCS, hub *ws.Hub, backplane *ws.Backplane) *Handler {
	return &Handler{repo: repo, tm: tm, gcs: gcs, hub: hub, backplane: backplane}
}
