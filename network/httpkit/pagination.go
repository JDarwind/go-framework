package httpkit

import (
	"math"
	"net/http"
	"strconv"
)

const (
	defaultPageSize = 10
	maxPageSize     = 100
)

// Page is the page asked by the client, from the page and page_size query parameters.
type Page struct {
	Number int
	Size   int
}

type pagination struct {
	Page       int `json:"page"`
	PageSize   int `json:"page_size"`
	TotalItems int `json:"total_items"`
	TotalPages int `json:"total_pages"`
}

// ParsePage reads page (from 1, default 1) and page_size (1 to 100, default 10).
func ParsePage(r *http.Request) (Page, *Error) {
	var details []Detail
	read := func(name string, fallback, max int, rangeMessage string) int {
		raw := r.URL.Query().Get(name)
		if raw == "" {
			return fallback
		}
		n, err := strconv.Atoi(raw)
		switch {
		case err != nil:
			details = append(details, Detail{"query." + name, DetailInvalidType, "Must be an integer"})
		case n < 1 || n > max:
			details = append(details, Detail{"query." + name, DetailOutOfRange, rangeMessage})
		}
		return n
	}
	page := Page{
		Number: read("page", 1, math.MaxInt32, "Must be at least 1"),
		Size:   read("page_size", defaultPageSize, maxPageSize, "Must be between 1 and 100"),
	}
	if details != nil {
		return Page{}, ErrValidationFailed.WithDetails(details...)
	}
	return page, nil
}

// TotalPages is at least 1: an empty collection has one empty page.
func (p Page) TotalPages(total int) int {
	size := p.Size
	if size < 1 {
		size = defaultPageSize
	}
	return max(1, (total+size-1)/size)
}

// Clamp brings the page inside the pages of a collection of total elements.
func (p Page) Clamp(total int) Page {
	if p.Size < 1 {
		p.Size = defaultPageSize
	}
	p.Number = min(max(p.Number, 1), p.TotalPages(total))
	return p
}

// Offset is the number of elements before this page.
func (p Page) Offset() int { return max(p.Number-1, 0) * p.Size }
