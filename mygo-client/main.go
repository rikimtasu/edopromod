package main

import (
	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/views"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	root := data.ResolveRuntimeRoot()

	var win *mygo.Window
	dispatch := func(fn func()) {
		if win != nil {
			win.Update(fn)
		} else {
			fn()
		}
	}

	app := views.NewApp(root, dispatch)
	views.AttachDuelController(app)

	mygo.App.WhenReady(func() {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "EDOProMod — MyGo GPU Edition",
			Width:     1440,
			Height:    900,
			MinWidth:  1024,
			MinHeight: 640,
			Content:   ui.View(app.View),
		})
		app.StartAsync()
	})

	mygo.App.Run()
}
