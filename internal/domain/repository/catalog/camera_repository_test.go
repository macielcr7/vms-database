package catalog

import "testing"

func TestCameraRepository_InterfaceCompiles(t *testing.T) {
	var _ CameraReadRepository = (CameraReadRepository)(nil)
	var _ CameraWriteRepository = (CameraWriteRepository)(nil)
	var _ CameraRepository = (CameraRepository)(nil)
}
