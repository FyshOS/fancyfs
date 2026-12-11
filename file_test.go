package fancyfs

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
)

func writeTestPNG(t *testing.T, path string, w, h int) fyne.URI {
	f, err := os.Create(path)
	assert.Nil(t, err)
	defer f.Close()
	assert.Nil(t, png.Encode(f, image.NewNRGBA(image.Rect(0, 0, w, h))))

	return storage.NewFileURI(path)
}

func TestDetailsForFile(t *testing.T) {
	dir := t.TempDir()
	wide := writeTestPNG(t, filepath.Join(dir, "wide.png"), 400, 100)
	small := writeTestPNG(t, filepath.Join(dir, "small.PNG"), 20, 10)

	ff, err := DetailsForFile(wide)
	assert.Nil(t, err)
	assert.Nil(t, ff.PreviewResource)
	assert.Equal(t, image.Pt(PreviewSize, PreviewSize/4), ff.PreviewImage.Bounds().Size())

	again, err := DetailsForFile(wide)
	assert.Nil(t, err)
	assert.Same(t, ff, again) // remembered

	ff, err = DetailsForFile(small)
	assert.Nil(t, err)
	assert.Equal(t, image.Pt(20, 10), ff.PreviewImage.Bounds().Size())
}

func TestDetailsForFile_HEIC(t *testing.T) {
	path, err := filepath.Abs(filepath.Join("testdata", "photo.heic")) // 400x200
	assert.Nil(t, err)

	ff, err := DetailsForFile(storage.NewFileURI(path))
	assert.Nil(t, err)
	assert.Equal(t, image.Pt(PreviewSize, PreviewSize/2), ff.PreviewImage.Bounds().Size())
}

func TestDetailsForFile_Changed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pic.png")
	pic := writeTestPNG(t, path, 400, 100)
	ff, err := DetailsForFile(pic)
	assert.Nil(t, err)
	assert.Equal(t, PreviewSize, ff.PreviewImage.Bounds().Dx())

	writeTestPNG(t, path, 100, 400)
	later := time.Now().Add(time.Minute)
	assert.Nil(t, os.Chtimes(path, later, later))
	ff, err = DetailsForFile(pic)
	assert.Nil(t, err)
	assert.Equal(t, PreviewSize, ff.PreviewImage.Bounds().Dy())
}

func TestDetailsForFile_Vector(t *testing.T) {
	ff, err := DetailsForFile(storage.NewFileURI(filepath.Join("testdata", ".background.svg")))

	assert.Nil(t, err)
	assert.Nil(t, ff.PreviewImage)
	assert.NotNil(t, ff.PreviewResource)
}

func TestDetailsForFile_NoMetadata(t *testing.T) {
	dir := t.TempDir()
	broken := filepath.Join(dir, "broken.png")
	assert.Nil(t, os.WriteFile(broken, []byte("not an image"), 0o644))
	text := filepath.Join(dir, "notes.txt")
	assert.Nil(t, os.WriteFile(text, []byte("hello"), 0o644))
	folder := filepath.Join(dir, "folder.png")
	assert.Nil(t, os.Mkdir(folder, 0o755))
	remote, _ := storage.ParseURI("https://example.com/pic.png")

	for _, u := range []fyne.URI{
		storage.NewFileURI(broken), storage.NewFileURI(text),
		storage.NewFileURI(folder), remote,
	} {
		ff, err := DetailsForFile(u)
		assert.Nil(t, ff, u.String())
		assert.Equal(t, ErrNoMetadata, err, u.String())
	}

	ff, err := DetailsForFile(storage.NewFileURI(filepath.Join(dir, "missing.png")))
	assert.Nil(t, ff)
	assert.True(t, os.IsNotExist(err))
}

func TestDetailsForFile_nil(t *testing.T) {
	ff, err := DetailsForFile(nil)
	assert.Nil(t, ff)
	assert.Nil(t, err)

	ff, err = DetailsForFileAsync(nil, nil)
	assert.Nil(t, ff)
	assert.Nil(t, err)
}

func TestDetailsForFileAsync(t *testing.T) {
	pic := writeTestPNG(t, filepath.Join(t.TempDir(), "pic.png"), 300, 300)

	loaded := make(chan struct{}, 2)
	ff, err := DetailsForFileAsync(pic, func() { loaded <- struct{}{} })
	assert.Nil(t, ff)
	assert.Equal(t, ErrLoading, err)
	// asking again while it loads waits for the same result
	_, err = DetailsForFileAsync(pic, func() { loaded <- struct{}{} })
	assert.Equal(t, ErrLoading, err)

	for i := 0; i < 2; i++ {
		select {
		case <-loaded:
		case <-time.After(5 * time.Second):
			t.Fatal("preview was not loaded")
		}
	}

	ff, err = DetailsForFileAsync(pic, func() { t.Error("should not load again") })
	assert.Nil(t, err)
	assert.Equal(t, image.Pt(PreviewSize, PreviewSize), ff.PreviewImage.Bounds().Size())
}
