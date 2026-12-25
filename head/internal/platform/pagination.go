package platform

import "math"

// PageOffsetOverflows reports whether (page-1)*pageSize would overflow int
// before reaching SQL OFFSET or slice indexing.
func PageOffsetOverflows(page, pageSize int) bool {
	if page <= 1 || pageSize <= 0 {
		return false
	}
	return page-1 > math.MaxInt/pageSize
}
