package controllers

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBusyAndHealth(t *testing.T) {
	c := New()
	if cap(c.slots) != 2 {
		t.Fatal("expected two simultaneous requests")
	}
	c.slots <- struct{}{}
	c.slots <- struct{}{}
	check := func(h http.HandlerFunc, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest(http.MethodPost, "/", nil))
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
			t.Fatalf("%d %v %s", w.Code, w.Header(), w.Body)
		}
	}
	check(c.Maneuvers, 503)
	check(c.Health, 200)
	<-c.slots
	check(c.Maneuvers, 400)
	check(c.Maneuvers, 400)
}
