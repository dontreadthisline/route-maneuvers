package controllers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"route-maneuvers/app/services"
	"route-maneuvers/internal/route"
)

const maxBody = 8 << 20

type Controller struct {
	slots chan struct{}
}

func New() *Controller {
	return &Controller{slots: make(chan struct{}, 2)}
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (c *Controller) Health(w http.ResponseWriter, _ *http.Request) {
	write(w, http.StatusOK, map[string]string{"status": "ok", "service": "route-maneuvers"})
}

func decode(r io.Reader, fc *route.Route) error {
	d := json.NewDecoder(r)
	if err := d.Decode(fc); err != nil {
		return err
	}
	err := d.Decode(new(any))
	if err == io.EOF {
		return nil
	}
	if err == nil {
		return errors.New("extra object")
	}
	return err
}

func (c *Controller) Maneuvers(w http.ResponseWriter, r *http.Request) {
	// Keep the slot until encoding completes. The health endpoint bypasses this limit.
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	default:
		write(w, http.StatusServiceUnavailable, map[string]string{"detail": "服务繁忙"})
		return
	}

	var fc route.Route
	if err := decode(http.MaxBytesReader(w, r.Body, maxBody), &fc); err != nil {
		code := http.StatusBadRequest
		var size *http.MaxBytesError
		if errors.As(err, &size) {
			code = http.StatusRequestEntityTooLarge
		}
		write(w, code, map[string]string{"detail": "请求体必须是单份路线 GeoJSON，最大 8 MiB"})
		return
	}
	result, err := services.Generate(fc, r.URL.Query().Get("algorithm"))
	if err != nil {
		code := http.StatusUnprocessableEntity
		if errors.Is(err, services.ErrAlgorithm) {
			code = http.StatusBadRequest
		}
		write(w, code, map[string]string{"detail": err.Error()})
		return
	}
	write(w, http.StatusOK, result)
}
