package model

// URLMapping links a short identifier to the original URL.
type URLMapping struct {
	ID          string
	OriginalURL string
	UserID      string
}

// URLAlreadyExistsError carries the short ID already assigned to an original URL.
type URLAlreadyExistsError struct {
	ID string
}

func (e *URLAlreadyExistsError) Error() string {
	return "original URL already exists"
}
