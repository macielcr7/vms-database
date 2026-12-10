package catalog

import "testing"

func TestDvrRepository_InterfaceCompiles(t *testing.T) {
	var _ DvrReadRepository = (DvrReadRepository)(nil)
	var _ DvrWriteRepository = (DvrWriteRepository)(nil)
	var _ DvrRepository = (DvrRepository)(nil)
}
