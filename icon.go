package fancyfs

import (
	"os"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Where the artwork of a folder sits on its icon, as a fraction of the icon size.
const (
	folderInsetX      = 10.0 / 64
	folderInsetTop    = 20.0 / 64
	folderInsetBottom = 15.0 / 64
)

// FileIcon is an icon widget with the fancy additions drawn as well.
// Folders are overlaid with their artwork and image files show a preview
// in place of the standard icon.
type FileIcon struct {
	widget.BaseWidget

	// URI is the file or folder to show, use SetURI to change it later.
	URI fyne.URI
}

// NewFileIcon creates a fancy icon for the file or folder at uri, which can
// be nil when it will be set later.
func NewFileIcon(uri fyne.URI) *FileIcon {
	i := &FileIcon{URI: uri}
	i.ExtendBaseWidget(i)
	return i
}

// SetURI changes the file or folder that this icon shows.
func (i *FileIcon) SetURI(uri fyne.URI) {
	i.URI = uri
	i.Refresh()
}

// MinSize returns the size that this widget should not shrink below
func (i *FileIcon) MinSize() fyne.Size {
	i.ExtendBaseWidget(i)
	return i.BaseWidget.MinSize()
}

// CreateRenderer is a private method to Fyne which links this widget to its renderer
func (i *FileIcon) CreateRenderer() fyne.WidgetRenderer {
	i.ExtendBaseWidget(i)

	base := widget.NewFileIcon(i.URI)
	over := &canvas.Image{FillMode: canvas.ImageFillContain}
	r := &fileIconRenderer{icon: i, base: base, over: over, objects: []fyne.CanvasObject{base, over}}
	r.update()
	return r
}

type fileIconRenderer struct {
	icon *FileIcon

	base    *widget.FileIcon
	over    *canvas.Image
	preview bool // over is a preview, shown in place of the base icon
	objects []fyne.CanvasObject
}

func (r *fileIconRenderer) Layout(size fyne.Size) {
	r.base.Resize(size)

	side := fyne.Min(size.Width, size.Height)
	pos := fyne.NewPos((size.Width-side)/2, (size.Height-side)/2)
	if r.preview {
		r.over.Resize(fyne.NewSize(side, side))
		r.over.Move(pos)
		return
	}

	r.over.Resize(fyne.NewSize(side*(1-folderInsetX*2), side*(1-folderInsetTop-folderInsetBottom)))
	r.over.Move(pos.AddXY(side*folderInsetX, side*folderInsetTop))
}

func (r *fileIconRenderer) MinSize() fyne.Size {
	return r.base.MinSize()
}

func (r *fileIconRenderer) Refresh() {
	r.base.SetURI(r.icon.URI)
	r.update()
	r.Layout(r.icon.Size())

	r.over.Refresh()
	canvas.Refresh(r.icon)
}

func (r *fileIconRenderer) Objects() []fyne.CanvasObject {
	return r.objects
}

func (r *fileIconRenderer) Destroy() {
}

// update sets the overlay to match the fancy details of the current URI.
func (r *fileIconRenderer) update() {
	r.preview = false
	r.over.File = ""
	r.over.Resource = nil
	r.over.Image = nil
	r.over.FillMode = canvas.ImageFillContain

	u := r.icon.URI
	if folder := cachedDetailsForFolder(u); folder != nil {
		if folder.BackgroundResource != nil {
			r.over.Resource = theme.NewColoredResource(folder.BackgroundResource, theme.ColorNameBackground)
		} else if folder.BackgroundURI != nil {
			r.over.File = folder.BackgroundURI.Path()
		}
		r.over.FillMode = folder.BackgroundFill
	} else if file, err := DetailsForFileAsync(u, func() { fyne.Do(func() { r.loaded(u) }) }); file != nil && err == nil {
		r.over.Image = file.PreviewImage
		r.over.Resource = file.PreviewResource
		r.preview = true
	}

	r.over.Hidden = r.over.File == "" && r.over.Resource == nil && r.over.Image == nil
	r.base.Hidden = r.preview
}

// loaded is called once the details of u have been read in the background,
// by which time the icon could be showing something else.
func (r *fileIconRenderer) loaded(u fyne.URI) {
	if r.icon.URI != nil && r.icon.URI.String() == u.String() {
		r.Refresh()
	}
}

type folderDetails struct {
	details  *FancyFolder
	modified time.Time
}

var folders = struct {
	mu    sync.Mutex
	items map[string]*folderDetails
}{items: make(map[string]*folderDetails)}

// cachedDetailsForFolder is DetailsForFolder for local folders, remembering
// the answer until the content of the folder changes. It returns nil for
// anything else, or when the folder has nothing fancy about it.
func cachedDetailsForFolder(dir fyne.URI) *FancyFolder {
	if dir == nil || dir.Scheme() != "file" {
		return nil
	}
	path := dir.Path()
	if trimmed := strings.TrimRight(path, "/"); trimmed != "" {
		path = trimmed
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return nil
	}

	folders.mu.Lock()
	defer folders.mu.Unlock()
	if d, ok := folders.items[path]; ok && d.modified.Equal(info.ModTime()) {
		return d.details
	}

	details, err := DetailsForFolder(storage.NewFileURI(path))
	if err != nil {
		details = nil
	}
	if len(folders.items) >= previewCacheSize {
		folders.items = make(map[string]*folderDetails)
	}
	folders.items[path] = &folderDetails{details: details, modified: info.ModTime()}
	return details
}
