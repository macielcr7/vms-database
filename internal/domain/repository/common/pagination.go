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

// MaxLegacyBatchLimit matches the scheduler's supported legacy batch size.
const MaxLegacyBatchLimit uint32 = 1000

// NormalizeBatchLimit defaults an unspecified batch to 100 and applies its ceiling.
func NormalizeBatchLimit(limit, ceiling uint32) uint32 {
	if limit == 0 {
		limit = 100
	}
	return min(limit, ceiling)
}
