package common

type Pagination struct {
	Page    int
	PerPage int
	Sort    string
	Order   string
	Query   string
}

func NormalizePage(page int) int {
	if page <= 0 {
		return 1
	}
	return page
}

func NormalizePerPage(perPage int) int {
	if perPage <= 0 {
		return 20
	}
	if perPage > 100 {
		return 100
	}
	return perPage
}
