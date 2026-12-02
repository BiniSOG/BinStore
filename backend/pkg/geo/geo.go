// Package geo contains distance and ETA helpers.
package geo

import "math"

// AvgSpeedKmh is the assumed average rider speed in the city.
const AvgSpeedKmh = 20.0

// DistanceKm returns the great-circle distance between two points.
func DistanceKm(lat1, lng1, lat2, lng2 float64) float64 {
	const r = 6371.0
	dLat := (lat2 - lat1) * math.Pi / 180
	dLng := (lng2 - lng1) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180)*math.Cos(lat2*math.Pi/180)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return r * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

// TravelMinutes estimates riding time for a distance, using a 1.3 road factor.
func TravelMinutes(km float64) float64 {
	return km * 1.3 / AvgSpeedKmh * 60
}

// ETAMinutes estimates total delivery time: store prep + travel + handover buffer.
func ETAMinutes(prepMinutes int, km float64) int {
	return int(math.Ceil(float64(prepMinutes) + TravelMinutes(km) + 2))
}
