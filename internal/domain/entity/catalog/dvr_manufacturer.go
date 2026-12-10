package catalog

import "strings"

const (
	DvrManufacturerDahua     = "dahua"
	DvrManufacturerHikvision = "hikvision"
)

const (
	dvrManufacturerAliasIntelbras         = "intelbras"
	dvrManufacturerAliasDahuaIntelbras    = "dahua/intelbras"
	dvrManufacturerAliasDahuaIntelbrasAlt = "dahua-intelbras"
)

func NormalizeDvrManufacturer(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))

	switch normalized {
	case DvrManufacturerDahua, dvrManufacturerAliasIntelbras, dvrManufacturerAliasDahuaIntelbras, dvrManufacturerAliasDahuaIntelbrasAlt:
		return DvrManufacturerDahua
	case DvrManufacturerHikvision:
		return DvrManufacturerHikvision
	default:
		return normalized
	}
}

func IsSupportedDvrManufacturer(value string) bool {
	switch NormalizeDvrManufacturer(value) {
	case DvrManufacturerDahua, DvrManufacturerHikvision:
		return true
	default:
		return false
	}
}
