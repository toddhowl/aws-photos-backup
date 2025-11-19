package photosbackup

import (
	"log"
	"os"
	"time"

	"github.com/rwcarlsen/goexif/exif"
)

type PhotoMeta struct {
	Path      string
	Taken     time.Time
	Camera    string
	Latitude  float64
	Longitude float64
}

// getPhotoMeta returns EXIF date, camera, and GPS info, or mod time if EXIF is missing.
func getPhotoMeta(path string) (PhotoMeta, error) {
	meta := PhotoMeta{Path: path}
	f, err := os.Open(path)
	if err != nil {
		return meta, err
	}
	defer f.Close()
	x, err := exif.Decode(f)
	if err == nil {
		dt, err := x.DateTime()
		if err == nil {
			meta.Taken = dt
		}
		if cam, err := x.Get(exif.Model); err == nil {
			meta.Camera, _ = cam.StringVal()
		}
		if lat, long, err := x.LatLong(); err == nil {
			meta.Latitude = lat
			meta.Longitude = long
		}
	}
	if meta.Taken.IsZero() {
		info, err := os.Stat(path)
		if err == nil {
			meta.Taken = info.ModTime()
		}
	}
	return meta, nil
}

// GetPhotoMetaLogged returns EXIF metadata and logs it for each photo.
func GetPhotoMetaLogged(path string) (PhotoMeta, error) {
	meta, err := getPhotoMeta(path)
	if err != nil {
		log.Printf("[ERROR] Could not extract EXIF for %s: %v", path, err)
		return meta, err
	}
	log.Printf("[EXIF] %s | Date: %s | Camera: %s | GPS: (%f, %f)",
		meta.Path, meta.Taken.Format(time.RFC3339), meta.Camera, meta.Latitude, meta.Longitude)
	return meta, nil
}
