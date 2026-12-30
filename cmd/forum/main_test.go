package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "reviews.json")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDecodeReviewsArray(t *testing.T) {
	reviews, err := decodeReviews(writeTemp(t, `[{"id":"R01-FOR-01","outcome":"supports","source":"s","note":"n"}]`))
	if err != nil || len(reviews) != 1 || reviews[0].ID != "R01-FOR-01" || reviews[0].Outcome != "supports" {
		t.Fatalf("reviews=%+v err=%v", reviews, err)
	}
}

func TestDecodeReviewsWrapped(t *testing.T) {
	reviews, err := decodeReviews(writeTemp(t, `{"reviews":[{"id":"A","outcome":"inconclusive"}]}`))
	if err != nil || len(reviews) != 1 || reviews[0].ID != "A" {
		t.Fatalf("reviews=%+v err=%v", reviews, err)
	}
}

func TestDecodeReviewsRejectsUnknownAndBad(t *testing.T) {
	if _, err := decodeReviews(writeTemp(t, `[{"id":"A","outcome":"supports","bogus":1}]`)); err == nil {
		t.Fatal("unknown field accepted")
	}
	if _, err := decodeReviews(writeTemp(t, `{"nope":[]}`)); err == nil {
		t.Fatal("bad envelope accepted")
	}
	if _, err := decodeReviews(writeTemp(t, ``)); err == nil {
		t.Fatal("empty accepted")
	}
}
