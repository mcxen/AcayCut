package editor

import (
	"fmt"
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *AppState) renderQueuePanel() {
	ui.Column().Style(styleQueuePanel).Children(func() {
		ui.Column().Style(styleCard, s.Grow(1), s.MinHeight(180), s.Padding(10)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(iconFolderOpen).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Accent))
					ui.Text("视频队列").Style(s.FontSize(13), s.FontWeight(s.Semibold))
					ui.Text(func() string { return fmt.Sprintf("%d", len(a.Assets.Get())) }).Style(styleMutedSmall)
				})
				ui.Button("").Label("添加视频").Tooltip("添加多个视频").
					Style(styleIconBtn, s.Width(26), s.Height(26)).
					OnClick(a.OpenVideoDialog).
					Children(func() { ui.Icon(iconPlus).Style(s.Width(14), s.Height(14)) })
			})

			ui.Show(func() bool { return len(a.Assets.Get()) == 0 }, func() {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					ui.Icon(iconAppLogo).Style(s.Width(32), s.Height(32), s.TextColor(s.Palette.TextMuted))
					ui.Text("添加视频开始剪辑").Style(styleMutedSmall)
					ui.Button("打开视频").Style(stylePillButton).OnClick(a.OpenVideoDialog)
				})
			}, func() {
				ui.List(a.Assets, func(asset VideoAsset) int { return asset.ID }, func(asset VideoAsset, row ui.ListRow) {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Box().Style(
							s.Width(3), s.Height(34), s.Radius(999),
							s.Background(s.Palette.Border),
							s.When(func() bool { return a.ActiveAssetID.Get() == asset.ID }, s.Background(s.Palette.Accent)),
						)
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(asset.Name).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true))
							ui.Text(asset.Status).Style(styleMutedSmall, s.SingleLine(true))
						})
						ui.Text(func() string {
							if asset.Info == nil {
								return "—"
							}
							return fmt.Sprintf("%d×%d", asset.Info.Width, asset.Info.Height)
						}).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
					})
				}).Select(a.QueueSelectedID).
					RowLabel(func(asset VideoAsset) string { return asset.Name }).
					RowHeight(54).
					RowStyle(styleQueueRow).
					Style(s.Grow(1), s.MinHeight(0)).
					OnChange(func() { a.ActivateAsset(a.QueueSelectedID.Peek()) })
			})

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(4, 2, 0, 2)).Children(func() {
				ui.Checkbox(a.SharedCrop, "统一裁剪比例").
					Label("统一裁剪比例").
					Tooltip("当前裁剪比例同步到队列中的其他视频").
					Style(s.FontSize(11)).
					OnChange(a.SyncCropNow)
				ui.Text(func() string {
					if a.SharedCrop.Get() {
						return "已同步"
					}
					return "独立"
				}).Style(styleMutedSmall)
			})
		})

		ui.Column().Style(styleCard, s.Height(226), s.NoShrink(true), s.Padding(10)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(iconExport).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent))
					ui.Text("任务列表").Style(s.FontSize(13), s.FontWeight(s.Semibold))
				})
				ui.Button("").Label("清空完成").Tooltip("清空已完成任务").
					Disabled(func() bool {
						for _, task := range a.Tasks.Get() {
							if task.Status == TaskDone || task.Status == TaskFailed || task.Status == TaskCancelled {
								return false
							}
						}
						return true
					}).
					Style(styleIconBtn, s.Width(26), s.Height(26)).
					OnClick(a.ClearCompletedTasks).
					Children(func() { ui.Icon(iconTrash).Style(s.Width(13), s.Height(13)) })
			})

			ui.Show(func() bool { return len(a.Tasks.Get()) == 0 }, func() {
				ui.Text("暂无任务").Style(styleMutedSmall, s.Padding(14, 0))
			}, func() {
				ui.List(a.Tasks, func(task TaskItem) int { return task.ID }, func(task TaskItem, _ ui.ListRow) {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
							ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
								ui.Box().Style(
									s.Width(7), s.Height(7), s.Radius(999),
									s.Background(taskStatusColor(task.Status)),
								)
								ui.Text(task.Title).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.SingleLine(true))
							})
							ui.Text(filepath.Base(task.Path)).Style(styleMutedSmall, s.SingleLine(true))
							ui.Text(taskStatusText(task)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
						})
					})
				}).RowHeight(58).
					RowStyle(styleTaskRow).
					Style(s.Grow(1), s.MinHeight(0))
			})
		})
	})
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
