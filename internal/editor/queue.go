package editor

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	kkubai "github.com/mcxen/AcayCut/internal/kubaiicon/kubai"
	kline "github.com/mcxen/AcayCut/internal/kubaiicon/line"
)

func (a *AppState) renderQueuePanel() {
	ui.Column().Style(styleQueuePanel, s.Gap(0)).Children(func() {
		// Flat Video Queue section (directly on frosted sidebar, zero nested card)
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(140)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(8, 10, 4, 12), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
					ui.Text("视频").Style(styleSectionTitle)
					ui.Show(func() bool { return len(a.Assets.Get()) > 0 }, func() {
						ui.Text(func() string { return fmt.Sprintf("%d", len(a.Assets.Get())) }).Style(styleMutedSmall, styleTabular)
					})
				})
				addHovered := ui.NewSignal(false)
				ui.Button("").Label("添加视频到队列").Tooltip("添加更多视频到队列").
					Style(styleIconBtn, s.Width(24), s.Height(24)).
					OnHover(addHovered.Set).
					OnClick(a.OpenVideoDialog).
					Children(func() { kubaiLine(kline.Plus(), 13, withLineHovered(addHovered)) })
			})

			ui.Show(func() bool { return len(a.Assets.Get()) == 0 }, func() {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(12)).Children(func() {
					kubaiLayered(kkubai.Film(), 30, kkubai.Soft, false, nil)
					ui.Text("拖入视频或点击添加").Style(styleMutedSmall)
				})
			}, func() {
				ui.List(a.Assets, func(asset VideoAsset) int { return asset.ID }, func(asset VideoAsset, row ui.ListRow) {
					row.Element().ContextMenu(func(m *ui.Menu) {
						m.Item("切换到此视频").Disabled(a.ActiveAssetID.Peek() == asset.ID || a.ExportRunning.Peek()).OnClick(func() {
							a.ActivateAsset(asset.ID)
						})
						m.Item("在文件夹中显示源文件").Disabled(asset.Path == "").OnClick(func() {
							a.RevealPath(asset.Path)
						})
						m.Separator()
						m.Item("从队列移除").Danger().Disabled(a.ExportRunning.Peek() && a.ActiveAssetID.Peek() == asset.ID).OnClick(func() {
							a.RemoveAsset(asset.ID)
						})
					})

					tip := asset.Path
					if tip == "" {
						tip = asset.Name
					}
					if asset.Info != nil {
						tip = fmt.Sprintf("%s\n%d×%d", tip, asset.Info.Width, asset.Info.Height)
					}

					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Box().Style(
							s.Width(3), s.Height(16), s.Radius(999), s.NoShrink(true),
							s.Background(s.Transparent),
							s.When(row.Selected, s.Background(s.Palette.Accent)),
						)
						ui.Text(asset.Name).Tooltip(tip).Style(
							s.Grow(1), s.MinWidth(0),
							s.FontSize(12), s.FontWeight(s.Medium),
							s.When(row.Selected, s.FontWeight(s.Semibold)),
							s.TextColor(s.Palette.Text),
							s.SingleLine(true),
						)
					})
				}).Select(a.QueueSelectedID).
					SelectionColor(colorRowActive).
					SelectionTextColor(s.Palette.Text).
					RowLabel(func(asset VideoAsset) string { return asset.Name }).
					RowHeight(34).
					RowStyle(styleQueueRow).
					Style(s.Grow(1), s.MinHeight(0), s.Padding(2, 6, 6, 6), s.Gap(2)).
					OnChange(func() { a.ActivateAsset(a.QueueSelectedID.Peek()) })
			})
		})

		// Hairline section separator
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(colorGlassBorder), s.NoShrink(true))

		// Flat Task section
		ui.Column().Style(s.Width(s.Fill), s.Height(184), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(8, 10, 4, 12), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
					ui.Text("任务").Style(styleSectionTitle)
					ui.Show(func() bool { return len(a.Tasks.Get()) > 0 }, func() {
						ui.Text(func() string { return fmt.Sprintf("%d", len(a.Tasks.Get())) }).Style(styleMutedSmall, styleTabular)
					})
				})
				clearHovered := ui.NewSignal(false)
				ui.Button("").Label("清空完成").Tooltip("清空已完成任务").
					Disabled(func() bool {
						for _, task := range a.Tasks.Get() {
							if task.Status == TaskDone || task.Status == TaskFailed || task.Status == TaskCancelled {
								return false
							}
						}
						return true
					}).
					Style(styleIconBtn, s.Width(24), s.Height(24)).
					OnHover(clearHovered.Set).
					OnClick(a.ClearCompletedTasks).
					Children(func() { kubaiLine(kline.Trash(), 12, withLineHovered(clearHovered)) })
			})

			ui.Show(func() bool { return len(a.Tasks.Get()) == 0 }, func() {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text("暂无任务").Style(styleMutedSmall)
				})
			}, func() {
				ui.List(a.Tasks, func(task TaskItem) int { return task.ID }, func(task TaskItem, _ ui.ListRow) {
					statusStr := taskStatusText(task)
					badgeStr := taskStatusBadge(task)
					tip := task.Title + " · " + statusStr
					if task.Path != "" {
						tip += "\n" + task.Path
					}
					ui.Column().Tooltip(tip).Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0), s.Grow(1)).Children(func() {
								ui.Box().Style(
									s.Width(6), s.Height(6), s.Radius(999), s.NoShrink(true),
									s.Background(taskStatusColor(task.Status)),
								)
								ui.Text(task.Title).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.SingleLine(true))
							})
							ui.Text(badgeStr).Style(s.FontSize(10.5), s.TextColor(taskStatusColor(task.Status)), s.NoWrap(true), styleTabular)
						})
						if task.Status == TaskRunning && task.Progress > 0 {
							ui.ProgressBar(task.Progress).Label(task.Title+"进度").Style(s.Width(s.Fill), s.Height(2.5), s.Radius(2))
						}
					})
				}).RowHeight(36).
					RowStyle(styleTaskRow).
					Style(s.Grow(1), s.MinHeight(0), s.Padding(2, 6, 6, 6), s.Gap(2))
			})
		})
	})
}

func taskStatusBadge(task TaskItem) string {
	switch task.Status {
	case TaskRunning:
		if task.Progress > 0 {
			return fmt.Sprintf("%d%%", int(task.Progress*100))
		}
		return "运行中"
	case TaskDone:
		return "完成"
	case TaskFailed:
		return "失败"
	case TaskCancelled:
		return "已取消"
	default:
		return "排队"
	}
}

func taskStatusText(task TaskItem) string {
	switch task.Status {
	case TaskRunning:
		if task.Detail != "" {
			return task.Detail
		}
		return "进行中"
	case TaskDone:
		if task.Detail != "" {
			return task.Detail
		}
		return "已完成"
	case TaskFailed:
		if task.Detail != "" {
			return task.Detail
		}
		return "失败"
	case TaskCancelled:
		if task.Detail != "" {
			return task.Detail
		}
		return "已取消"
	default:
		return "排队中"
	}
}

func taskStatusColor(status TaskStatus) s.Color {
	switch status {
	case TaskRunning:
		return s.Palette.Accent
	case TaskDone:
		return s.Palette.Success
	case TaskFailed:
		return s.Palette.Danger
	case TaskCancelled:
		return s.Palette.TextMuted
	default:
		return s.Palette.Border
	}
}
