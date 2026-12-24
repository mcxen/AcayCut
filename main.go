package main

import (
	"log"
	"os"
	"runtime"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"github.com/mcxen/AcayCut/internal/editor"
	appupdater "github.com/mcxen/AcayCut/internal/updater"
)

func main() {
	var state *editor.AppState

	mygo.Use(updater.New(updater.Options{}))

	mygo.App.WhenReady(func() {
		appupdater.ApplySource(appupdater.LoadSource())
		editor.ApplyThemeSetting(editor.LoadAppSettings().Theme)

		var menuItems []*mygo.MenuItem
		if runtime.GOOS == "darwin" {
			menuItems = append(menuItems, &mygo.MenuItem{
				Label: "AcayCut",
				Submenu: []*mygo.MenuItem{
					{Role: mygo.RoleAbout},
					updater.MenuItem(),
					mygo.Separator(),
					{
						Label:       "设置…",
						Accelerator: "Cmd+,",
						Click: func(*mygo.MenuItem, *mygo.Window) {
							if state != nil {
								state.OpenSettingsWindow()
							}
						},
					},
					mygo.Separator(),
					{Role: mygo.RoleHide},
					{Role: mygo.RoleHideOthers},
					{Role: mygo.RoleUnhide},
					mygo.Separator(),
					{Role: mygo.RoleQuit},
				},
			})
		}

		fileItems := []*mygo.MenuItem{
			{
				Label:       "打开视频…",
				Accelerator: "CmdOrCtrl+O",
				Click: func(*mygo.MenuItem, *mygo.Window) {
					if state != nil {
						state.OpenVideoDialog()
					}
				},
			},
			{
				Label: "选择导出位置…",
				Click: func(*mygo.MenuItem, *mygo.Window) {
					if state != nil {
						state.ChooseOutputDialog()
					}
				},
			},
			mygo.Separator(),
			{
				Label:       "导出当前任务",
				Accelerator: "CmdOrCtrl+E",
				Click: func(*mygo.MenuItem, *mygo.Window) {
					if state != nil {
						state.TriggerPrimaryExport()
					}
				},
			},
		}
		if runtime.GOOS != "darwin" {
			fileItems = append(fileItems,
				mygo.Separator(),
				&mygo.MenuItem{
					Label:       "设置…",
					Accelerator: "Ctrl+,",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						if state != nil {
							state.OpenSettingsWindow()
						}
					},
				},
				updater.MenuItem(),
			)
		}
		fileItems = append(fileItems, mygo.Separator(), &mygo.MenuItem{Role: mygo.RoleClose})

		menuItems = append(menuItems,
			&mygo.MenuItem{Label: "文件", Submenu: fileItems},
			&mygo.MenuItem{Role: mygo.RoleEditMenu},
			&mygo.MenuItem{
				Label: "视图",
				Submenu: []*mygo.MenuItem{
					{
						Label:       "编辑视图",
						Accelerator: "CmdOrCtrl+1",
						Click: func(*mygo.MenuItem, *mygo.Window) {
							if state != nil {
								state.SetMode(editor.ModeEdit)
							}
						},
					},
					{
						Label:       "画面裁剪",
						Accelerator: "CmdOrCtrl+2",
						Click: func(*mygo.MenuItem, *mygo.Window) {
							if state != nil {
								state.ToggleCropOverlay()
							}
						},
					},
					{
						Label:       "视频压缩",
						Accelerator: "CmdOrCtrl+3",
						Click: func(*mygo.MenuItem, *mygo.Window) {
							if state != nil {
								state.ToggleRightDrawer(editor.DrawerCompress)
							}
						},
					},
					{
						Label:       "智能瘦身",
						Accelerator: "CmdOrCtrl+4",
						Click: func(*mygo.MenuItem, *mygo.Window) {
							if state != nil {
								state.ToggleRightDrawer(editor.DrawerSlim)
							}
						},
					},
					mygo.Separator(),
					{
						Label: "视频队列",
						Click: func(*mygo.MenuItem, *mygo.Window) {
							if state != nil {
								state.ToggleQueueDrawer()
							}
						},
					},
					{
						Label: "片段与参数",
						Click: func(*mygo.MenuItem, *mygo.Window) {
							if state != nil {
								state.ToggleRightDrawer(editor.DrawerSegments)
							}
						},
					},
					mygo.Separator(),
					{Role: mygo.RoleToggleFullScreen},
				},
			},
			&mygo.MenuItem{Role: mygo.RoleWindowMenu},
		)
		mygo.App.SetMenu(mygo.NewMenu(menuItems))

		var win *mygo.Window
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "AcayCut",
			Width:           1240,
			Height:          840,
			MinWidth:        980,
			MinHeight:       680,
			StateKey:        "main",
			TitleBarStyle:   mygo.TitleBarHidden,
			TitleBarHeight:  44,
			AutoHideMenuBar: runtime.GOOS != "darwin",
			BackgroundColor: "light-dark(#F5F6F8, #14161A)",
			Vibrancy:        mygo.VibrancyUnderWindow,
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
