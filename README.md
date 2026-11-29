# Fancy FS

A Go library for adding fancy additions to the filesystem.
This is useful for file managers and other tools that have a graphical representation of a users files and folders.

## Example

### Show a fancy icon

`fancyfs.FileIcon` is a fancy icon for files that draws overlays and previews when possible.
Folders are overlaid with their artwork and image files show a preview, loaded in the background and cached.

```go
icon := fancyfs.NewFileIcon(uri)

// later, such as when a list item is reused
icon.SetURI(other)
```

The functions below provide the same details if you would like to draw them yourself.

### Create an overlay image

This `over` image can be placed over a folder or other item indicating the type of content in a fancy folder.

```go
over := &canvas.Image{}

if ff, _ := fancyfs.DetailsForFolder(folderURI); ff != nil {
		if ff.BackgroundURI != nil {
			over.File = ff.BackgroundURI.Path()
		}
		if ff.BackgroundResource != nil {
			over.Resource = theme.NewColoredResource(ff.BackgroundResource, theme.ColorNameBackground)
		}
		s.over.FillMode = ff.BackgroundFill
	}
```
