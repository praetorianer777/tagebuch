package api

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	l := newLimiter(2, 10*time.Second)
	t0 := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	for i := range 2 {
		if ok, _ := l.take("anna", t0); !ok {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	if ok, wait := l.take("anna", t0); ok || wait != 10*time.Second {
		t.Fatalf("third attempt: %v, wait %s", ok, wait)
	}
	if ok, _ := l.take("bob", t0); !ok {
		t.Fatal("another key is limited too")
	}
	if ok, _ := l.take("anna", t0.Add(10*time.Second)); !ok {
		t.Fatal("no token after waiting")
	}
	l.give("anna", t0.Add(10*time.Second))
	if ok, _ := l.take("anna", t0.Add(10*time.Second)); !ok {
		t.Fatal("a right attempt did not give its token back")
	}
}

func TestLimiterDropsFullBuckets(t *testing.T) {
	l := newLimiter(1, time.Second)
	t0 := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	for i := range maxBuckets {
		l.take(string(rune('a'+i%26))+string(rune(i)), t0)
	}
	l.take("late", t0.Add(time.Minute))
	if len(l.buckets) > 1 {
		t.Fatalf("buckets kept: %d", len(l.buckets))
	}
}
