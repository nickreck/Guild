package lab

import "testing"

func TestAdd(t *testing.T) {
	var s Shelf
	s.Add(Book{Title: "A", Pages: 10})
	if len(s.Books) != 1 {
		t.Fatalf("got %d books, want 1", len(s.Books))
	}
}
