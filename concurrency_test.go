package pele_test

import (
	"sync"
	"testing"
	"time"

	pele "github.com/elvis972602/pele-go"
)

// TestRenderParsedConcurrent renders a gantt chart for different times. The
// schedule depends on the time and must not be stored in the parsed model.
func TestRenderParsedConcurrent(t *testing.T) {
	pm, err := pele.Parse("gantt\ndateFormat YYYY-MM-DD\nA :2d\nB :1d\n")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	draw := func(day int) string {
		at := now.AddDate(0, 0, day)
		sc, err := pele.RenderParsedScene(pm, pele.Options{Now: &at, Location: time.UTC})
		if err != nil {
			t.Error(err)
		}
		return sc.SVG()
	}
	var want [8]string
	for i := range want {
		want[i] = draw(i)
	}
	if want[0] == want[1] {
		t.Error("the output does not depend on the time")
	}
	var wait sync.WaitGroup
	for i := range want {
		wait.Go(func() {
			for range 20 {
				if draw(i) != want[i] {
					t.Errorf("day %d: the output differs from the first render", i)
					return
				}
			}
		})
	}
	wait.Wait()
}
