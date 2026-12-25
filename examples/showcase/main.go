package main

import "fyne.io/fyne/v2/app"

func main() {
	a := app.New()
	NewShowForm(a).Window.ShowAndRun()
}
