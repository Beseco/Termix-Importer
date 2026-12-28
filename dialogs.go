package main

import "github.com/wailsapp/wails/v2/pkg/runtime"

// Die Speichern- und Auswahlfenster von Windows gehören nicht zur Webseite: Die Sperre verdeckt sie nicht,
// und wer am PC sitzt, kann ein schon offenes Fenster noch bestätigen. Deshalb nur über diese Funktionen
// öffnen; sie liefern errLocked, wenn Raxoon vor oder während der Auswahl gesperrt wurde (Test ersetzt die Fenster).
var (
	saveDialog      = runtime.SaveFileDialog
	openDialog      = runtime.OpenFileDialog
	openFilesDialog = runtime.OpenMultipleFilesDialog
	folderDialog    = runtime.OpenDirectoryDialog
)

func unlockedDialog[T any](a *App, show func() (T, error)) (T, error) {
	var none T
	if a.locked() {
		return none, errLocked
	}
	v, err := show()
	if a.locked() {
		return none, errLocked
	}
	return v, err
}

func (a *App) askSave(o runtime.SaveDialogOptions) (string, error) {
	return unlockedDialog(a, func() (string, error) { return saveDialog(a.ctx, o) })
}

func (a *App) askOpen(o runtime.OpenDialogOptions) (string, error) {
	return unlockedDialog(a, func() (string, error) { return openDialog(a.ctx, o) })
}

func (a *App) askOpenFiles(o runtime.OpenDialogOptions) ([]string, error) {
	return unlockedDialog(a, func() ([]string, error) { return openFilesDialog(a.ctx, o) })
}

func (a *App) askFolder(o runtime.OpenDialogOptions) (string, error) {
	return unlockedDialog(a, func() (string, error) { return folderDialog(a.ctx, o) })
}
