package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/mux"

	"highload-service/models"
	"highload-service/services"
)

const (
	APIPrefix   = "/api"
	usersPath   = "/users"
	maxUserBody = 16 << 10
)

type UserHandler struct {
	users   *services.UserService
	publish func(models.UserEvent)
}

func NewUserHandler(users *services.UserService, publish func(models.UserEvent)) *UserHandler {
	return &UserHandler{users: users, publish: publish}
}

func (h *UserHandler) RegisterRoutes(router *mux.Router) {
	router.HandleFunc(usersPath, h.list).Methods(http.MethodGet)
	router.HandleFunc(usersPath, h.create).Methods(http.MethodPost)
	router.HandleFunc(usersPath+"/{id}", h.get).Methods(http.MethodGet)
	router.HandleFunc(usersPath+"/{id}", h.update).Methods(http.MethodPut)
	router.HandleFunc(usersPath+"/{id}", h.delete).Methods(http.MethodDelete)
}

func (h *UserHandler) list(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.users.List())
}

func (h *UserHandler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := readUserID(w, r)
	if !ok {
		return
	}

	user, err := h.users.Get(id)
	if err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *UserHandler) create(w http.ResponseWriter, r *http.Request) {
	input, ok := readUserInput(w, r)
	if !ok {
		return
	}

	user, err := h.users.Create(input)
	if err != nil {
		writeUserError(w, err)
		return
	}
	h.publishEvent("CREATE", user.ID)
	w.Header().Set("Location", APIPrefix+usersPath+"/"+strconv.Itoa(user.ID))
	writeJSON(w, http.StatusCreated, user)
}

func (h *UserHandler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := readUserID(w, r)
	if !ok {
		return
	}
	input, ok := readUserInput(w, r)
	if !ok {
		return
	}

	user, err := h.users.Update(id, input)
	if err != nil {
		writeUserError(w, err)
		return
	}
	h.publishEvent("UPDATE", user.ID)
	writeJSON(w, http.StatusOK, user)
}

func (h *UserHandler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := readUserID(w, r)
	if !ok {
		return
	}

	if err := h.users.Delete(id); err != nil {
		writeUserError(w, err)
		return
	}
	h.publishEvent("DELETE", id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *UserHandler) publishEvent(action string, id int) {
	if h.publish != nil {
		h.publish(models.UserEvent{Action: action, UserID: id, OccurredAt: time.Now().UTC()})
	}
}

func readUserID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "id must be a positive integer")
		return 0, false
	}
	return id, true
}

func readUserInput(w http.ResponseWriter, r *http.Request) (models.UserInput, bool) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxUserBody))
	decoder.DisallowUnknownFields()

	var input *models.UserInput
	if err := decoder.Decode(&input); err != nil {
		writeBodyError(w, err)
		return models.UserInput{}, false
	}
	if input == nil {
		writeError(w, http.StatusBadRequest, "body must contain a user object")
		return models.UserInput{}, false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeBodyError(w, err)
		return models.UserInput{}, false
	}
	return *input, true
}

func writeBodyError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "request body is too large")
		return
	}
	writeError(w, http.StatusBadRequest, "body must contain a single user object with name and email")
}

func writeUserError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, models.ErrInvalidName), errors.Is(err, models.ErrInvalidEmail):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, services.ErrUserNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, services.ErrEmailExists):
		writeError(w, http.StatusConflict, err.Error())
	default:
		slog.Error("user operation failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{Error: message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Debug("failed to write JSON response", "error", err)
	}
}
