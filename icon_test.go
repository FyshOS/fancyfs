package fancyfs

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/test"
)

func TestFileIcon_Folder(t *testing.T) {
	test.NewApp()
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain")
	assert.Nil(t, os.Mkdir(plain, 0o755))
	fancy := filepath.Join(dir, "fancy")
	assert.Nil(t, os.Mkdir(fancy, 0o755))
	writeTestPNG(t, filepath.Join(fancy, ".background.png"), 10, 10)

	icon := NewFileIcon(storage.NewFileURI(fancy + "/")) // a trailing separator is fine
	r := test.WidgetRenderer(icon).(*fileIconRenderer)
	icon.Resize(fyne.NewSize(64, 64))

	assert.Equal(t, filepath.ToSlash(filepath.Join(fancy, ".background.png")), r.over.File)
	assert.Equal(t, canvas.ImageFillCover, r.over.FillMode)
	assert.True(t, r.over.Visible())
	assert.True(t, r.base.Visible())
	assert.Equal(t, fyne.NewPos(10, 20), r.over.Position())
	assert.Equal(t, fyne.NewSize(44, 29), r.over.Size())

	icon.SetURI(storage.NewFileURI(plain))
	assert.Equal(t, "", r.over.File)
	assert.False(t, r.over.Visible())
	assert.True(t, r.base.Visible())

	// artwork added later is noticed
	writeTestPNG(t, filepath.Join(plain, ".background.png"), 10, 10)
	later := time.Now().Add(time.Minute)
	assert.Nil(t, os.Chtimes(plain, later, later))
	icon.Refresh()
	assert.Equal(t, filepath.ToSlash(filepath.Join(plain, ".background.png")), r.over.File)
}

func TestFileIcon_Preview(t *testing.T) {
	test.NewApp()
	dir := t.TempDir()
	pic := writeTestPNG(t, filepath.Join(dir, "pic.png"), 300, 200)
	text := filepath.Join(dir, "notes.txt")
	assert.Nil(t, os.WriteFile(text, []byte("hello"), 0o644))

	// Read it up front. An icon would load it in the background, and the test
	// driver then updates the widget from that goroutine.
	_, err := DetailsForFile(pic)
	assert.Nil(t, err)

	icon := NewFileIcon(pic)
	r := test.WidgetRenderer(icon).(*fileIconRenderer)
	icon.Resize(fyne.NewSize(80, 64))
	assert.True(t, r.preview)
	assert.NotNil(t, r.over.Image)
	assert.True(t, r.over.Visible())
	assert.False(t, r.base.Visible())
	assert.Equal(t, fyne.NewPos(8, 0), r.over.Position())
	assert.Equal(t, fyne.NewSize(64, 64), r.over.Size())
	// the extension is still written, as it is on the standard icon
	assert.Equal(t, ".png", r.ext.Text)
	assert.True(t, r.ext.Visible())
	assert.True(t, r.badge.Visible())
	assert.Equal(t, float32(14), r.ext.TextSize)
	assert.Equal(t, float32(64*extensionDown), r.ext.Position().Y)
	assert.Equal(t, r.ext.Position().Y-1, r.badge.Position().Y)
	_, _, _, alpha := r.badge.FillColor.RGBA()
	assert.InDelta(t, 0xffff*extensionOpacity, alpha, 0x200)

	// icons are reused, so other files must get the standard look back
	icon.SetURI(storage.NewFileURI(text))
	assert.False(t, r.preview)
	assert.Nil(t, r.over.Image)
	assert.False(t, r.ext.Visible())
	assert.False(t, r.badge.Visible())
	assert.False(t, r.over.Visible())
	assert.True(t, r.base.Visible())

	icon.SetURI(nil)
	assert.False(t, r.over.Visible())
}
