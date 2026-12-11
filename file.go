package fancyfs

import (
	"errors"
	"image"
	_ "image/gif" // decoders for the previews
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"golang.org/x/image/draw"

	_ "github.com/gen2brain/h265/heic"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// PreviewSize is the longest side, in pixels, of the preview made for a file.
const PreviewSize = 128

const (
	previewMaxPixels = 100000000 // larger images are not worth the memory to decode
	previewMaxSVG    = 2 << 20   // bytes
	previewCacheSize = 512
	previewWorkers   = 2
)

// ErrLoading is returned by DetailsForFileAsync while the details of a file
// are being read in the background.
var ErrLoading = errors.New("metadata for requested file is loading")

// FancyFile describes the fancy additions for a file.
// An image file has a preview, which will be set in one of the two fields.
type FancyFile struct {
	PreviewImage    image.Image   // raster images, scaled to fit PreviewSize
	PreviewResource fyne.Resource // vector images
}

// fileDetails is the cached outcome of loading a file, details is nil if
// there was nothing fancy to find.
type fileDetails struct {
	details  *FancyFile
	modified time.Time
	size     int64
}

func (d *fileDetails) result() (*FancyFile, error) {
	if d.details == nil {
		return nil, ErrNoMetadata
	}
	return d.details, nil
}

var files = struct {
	mu      sync.Mutex
	items   map[string]*fileDetails
	loading map[string][]func()
	workers chan struct{}
}{
	items:   make(map[string]*fileDetails),
	loading: make(map[string][]func()),
	workers: make(chan struct{}, previewWorkers),
}

// DetailsForFile returns the fancy details of a file, such as the preview of
// an image. ErrNoMetadata is returned for files that have none.
//
// Reading a large image takes a while, so a user interface should prefer
// DetailsForFileAsync. The details are remembered until the file changes.
func DetailsForFile(file fyne.URI) (*FancyFile, error) {
	if file == nil {
		return nil, nil
	}
	info, err := statPreviewable(file)
	if err != nil {
		return nil, err
	}

	path := file.Path()
	files.mu.Lock()
	d := cachedDetails(path, info)
	files.mu.Unlock()
	if d == nil {
		d = loadDetails(path, info)
		storeDetails(path, d)
	}
	return d.result()
}

// DetailsForFileAsync returns the fancy details of a file without waiting
// for it to be read. If they are not known yet ErrLoading is returned, and
// loaded is called once they can be requested again. That call comes from
// another goroutine, so use fyne.Do to update widgets from it.
//
// Like DetailsForFile it returns ErrNoMetadata for files that have none.
func DetailsForFileAsync(file fyne.URI, loaded func()) (*FancyFile, error) {
	if file == nil {
		return nil, nil
	}
	info, err := statPreviewable(file)
	if err != nil {
		return nil, err
	}

	path := file.Path()
	files.mu.Lock()
	defer files.mu.Unlock()
	if d := cachedDetails(path, info); d != nil {
		return d.result()
	}

	waiting, busy := files.loading[path]
	files.loading[path] = append(waiting, loaded)
	if busy {
		return nil, ErrLoading
	}

	go func() {
		files.workers <- struct{}{}
		d := loadDetails(path, info)
		<-files.workers
		storeDetails(path, d)

		files.mu.Lock()
		callbacks := files.loading[path]
		delete(files.loading, path)
		files.mu.Unlock()
		for _, cb := range callbacks {
			if cb != nil {
				cb()
			}
		}
	}()
	return nil, ErrLoading
}

// statPreviewable describes file if it is one that a preview can be made of,
// and returns ErrNoMetadata if it is not.
func statPreviewable(file fyne.URI) (os.FileInfo, error) {
	if file.Scheme() != "file" {
		return nil, ErrNoMetadata
	}
	switch strings.ToLower(file.Extension()) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".tif", ".tiff", ".heic", ".heif", ".svg":
	default:
		return nil, ErrNoMetadata
	}

	info, err := os.Stat(file.Path())
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, ErrNoMetadata
	}
	return info, nil
}

// cachedDetails returns what is known about path, unless the file has changed.
// The caller must hold the lock.
func cachedDetails(path string, info os.FileInfo) *fileDetails {
	d, ok := files.items[path]
	if !ok || !d.modified.Equal(info.ModTime()) || d.size != info.Size() {
		return nil
	}
	return d
}

func storeDetails(path string, d *fileDetails) {
	files.mu.Lock()
	defer files.mu.Unlock()

	if len(files.items) >= previewCacheSize {
		// start again, anything still in use is simply loaded once more
		files.items = make(map[string]*fileDetails)
	}
	files.items[path] = d
}

// loadDetails reads the image at path, which info describes.
func loadDetails(path string, info os.FileInfo) *fileDetails {
	d := &fileDetails{modified: info.ModTime(), size: info.Size()}

	if strings.EqualFold(filepath.Ext(path), ".svg") {
		if info.Size() > previewMaxSVG {
			return d
		}
		data, err := os.ReadFile(path)
		if err == nil {
			// the name identifies the content in Fyne's caches
			name := path + "@" + info.ModTime().String()
			d.details = &FancyFile{PreviewResource: fyne.NewStaticResource(name, data)}
		}
		return d
	}

	f, err := os.Open(path)
	if err != nil {
		return d
	}
	defer f.Close()

	cfg, _, err := image.DecodeConfig(f)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > previewMaxPixels {
		return d
	}
	if _, err = f.Seek(0, 0); err != nil {
		return d
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return d
	}

	d.details = &FancyFile{PreviewImage: scalePreview(img)}
	return d
}

// scalePreview shrinks img to fit within PreviewSize, keeping its proportions.
func scalePreview(img image.Image) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= PreviewSize && h <= PreviewSize {
		return img
	}

	if w >= h {
		w, h = PreviewSize, h*PreviewSize/w
	} else {
		w, h = w*PreviewSize/h, PreviewSize
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.BiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}
