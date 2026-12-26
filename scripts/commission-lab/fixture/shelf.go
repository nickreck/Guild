// Package lab keeps a small shelf of books.
package lab

// Book is one book on the shelf.
type Book struct {
	Title string
	Pages int
}

// Shelf is an ordered list of books.
type Shelf struct {
	Books []Book
}

// Add puts a book at the end of the shelf.
func (s *Shelf) Add(b Book) { s.Books = append(s.Books, b) }
