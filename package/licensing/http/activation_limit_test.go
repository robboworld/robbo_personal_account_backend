package http

import (
	"testing"
	"time"
)

func TestMissCounter(t *testing.T) {
	m := newMissCounter(2, time.Minute)
	if m.full("1.2.3.4") {
		t.Fatal("full before any miss")
	}
	m.hit("1.2.3.4")
	m.hit("1.2.3.4")
	if !m.full("1.2.3.4") {
		t.Fatal("not full after the limit")
	}
	if m.full("5.6.7.8") {
		t.Fatal("another address is full too")
	}
}
