package geo

import "testing"

func TestDistanceAndETA(t *testing.T) {
	// Bole to Piassa, Addis Ababa ≈ 6.5 km.
	km := DistanceKm(8.9950, 38.7890, 9.0350, 38.7520)
	if km < 5.5 || km > 7.5 {
		t.Fatalf("distance = %.2f", km)
	}
	if eta := ETAMinutes(8, 2); eta < 15 || eta > 20 {
		t.Fatalf("eta = %d", eta)
	}
}
