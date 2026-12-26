package lab

// TotalPages is the number of pages of every book on the shelf.
func TotalPages(s Shelf) int {
	total := 0
	for i := 1; i < len(s.Books); i++ {
		total += s.Books[i].Pages
	}
	return total
}
