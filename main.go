package main

import (
	"log"
	"os"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/mcxen/AcayCut/internal/editor"
)

func main() {
	var state *editor.AppState

	mygo.App.WhenReady(func() {
		var win *mygo.Window
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:             "AcayCut",
			Width:             1240,
			Height:            840,
			MinWidth:          980,
			MinHeight:         680,
			StateKey:          "main",
			TitleBarStyle:     mygo.TitleBarHidden,
			TitleBarHeight:    56,
			HideWindowButtons: runtime.GOOS == "windows",
			Content: ui.View(func() {
				state.View()
			}),
		})
		state = editor.NewAppState(win)

		if len(os.Args) > 1 {
			paths := make([]string, 0, len(os.Args)-1)
			for _, path := range os.Args[1:] {
				if st, err := os.Stat(path); err == nil && !st.IsDir() {
					paths = append(paths, path)
				}
			}
			if len(paths) > 0 {
				win.Update(func() { state.AddVideoAssets(paths) })
			}
		}
	})

	mygo.App.OnOpenFile(func(path string) {
		if state != nil && path != "" {
			state.LoadVideo(path)
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
