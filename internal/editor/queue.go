package editor

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	kduotone "github.com/mcxen/AcayCut/internal/kubaiicon/duotone"
	kkubai "github.com/mcxen/AcayCut/internal/kubaiicon/kubai"
	kline "github.com/mcxen/AcayCut/internal/kubaiicon/line"
)

func (a *AppState) renderQueuePanel() {
	activeAsset := ui.NewSelector(a.ActiveAssetID)

	ui.Column().Style(styleQueuePanel).Children(func() {
		ui.Column().Style(styleCard, s.Grow(1), s.MinHeight(180), s.Padding(10)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				queueHeaderHovered := ui.NewSignal(false)
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).OnHover(queueHeaderHovered.Set).Children(func() {
					kubaiDuo(kduotone.VideoLibrary(), 16, s.Palette.Accent, queueHeaderHovered)
					ui.Text("视频队列").Style(s.FontSize(13), s.FontWeight(s.Semibold))
					ui.Text(func() string { return fmt.Sprintf("%d", len(a.Assets.Get())) }).Style(styleMutedSmall, styleTabular)
				})
				addHovered := ui.NewSignal(false)
				ui.Button("").Label("添加视频到队列").Tooltip("添加更多视频到队列").
					Style(styleIconBtn, s.Width(26), s.Height(26)).
					OnHover(addHovered.Set).
					OnClick(a.OpenVideoDialog).
					Children(func() { kubaiLine(kline.Plus(), 14, withLineHovered(addHovered)) })
			})

			ui.Show(func() bool { return len(a.Assets.Get()) == 0 }, func() {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
					kubaiLayered(kkubai.Film(), 34, kkubai.Soft, false, nil)
					ui.Text("拖入视频或点击顶部打开").Style(styleMutedSmall)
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

					ui.Row().Style(
						s.Width(s.Fill), s.Gap(8), s.Align(s.Center),
						s.Padding(4, 6), s.Radius(7),
						s.When(func() bool { return activeAsset.Is(asset.ID) }, s.Background(colorRowActive)),
					).Children(func() {
						ui.Box().Style(
							s.Width(3), s.Height(32), s.Radius(999),
							s.Background(s.Palette.Border),
							s.When(func() bool { return activeAsset.Is(asset.ID) }, s.Background(s.Palette.Accent)),
						)
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(asset.Name).Tooltip(asset.Path).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.SingleLine(true))
							ui.Text(func() string {
								return assetDisplaySubtitle(asset, a.Assets.Get())
							}).Tooltip(asset.Path).Style(styleMutedSmall, s.SingleLine(true))
						})
						ui.Text(func() string {
							if asset.Info == nil {
								return "—"
							}
							return fmt.Sprintf("%d×%d", asset.Info.Width, asset.Info.Height)
						}).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.NoWrap(true), styleTabular)
					})
				}).Select(a.QueueSelectedID).
					RowLabel(func(asset VideoAsset) string { return asset.Name }).
					RowHeight(54).
					RowStyle(styleQueueRow).
					Style(s.Grow(1), s.MinHeight(0)).
					OnChange(func() { a.ActivateAsset(a.QueueSelectedID.Peek()) })
			})

			ui.Show(func() bool { return len(a.Assets.Get()) > 1 }, func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(4, 2, 0, 2)).Children(func() {
					ui.Text(func() string {
						return fmt.Sprintf("共 %d 个视频", len(a.Assets.Get()))
					}).Style(styleMutedSmall, styleTabular)
					ui.Text(func() string {
						if a.SharedCrop.Get() {
							return "裁剪比例已同步"
						}
						return "裁剪比例独立"
					}).Style(styleMutedSmall)
				})
			})
		})

		ui.Column().Style(styleCard, s.Height(226), s.NoShrink(true), s.Padding(10)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				taskHeaderHovered := ui.NewSignal(false)
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).OnHover(taskHeaderHovered.Set).Children(func() {
					kubaiDuo(kduotone.ListChecks(), 16, s.Palette.Accent, taskHeaderHovered)
					ui.Text("任务列表").Style(s.FontSize(13), s.FontWeight(s.Semibold))
					ui.Text(func() string { return fmt.Sprintf("%d", len(a.Tasks.Get())) }).Style(styleMutedSmall, styleTabular)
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
					Style(styleIconBtn, s.Width(26), s.Height(26)).
					OnHover(clearHovered.Set).
					OnClick(a.ClearCompletedTasks).
					Children(func() { kubaiLine(kline.Trash(), 13, withLineHovered(clearHovered)) })
			})

			ui.Show(func() bool { return len(a.Tasks.Get()) == 0 }, func() {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text("暂无任务").Style(styleMutedSmall)
				})
			}, func() {
				ui.List(a.Tasks, func(task TaskItem) int { return task.ID }, func(task TaskItem, _ ui.ListRow) {
					statusStr := taskStatusText(task)
					badgeStr := taskStatusBadge(task)
					tip := statusStr
					if task.Path != "" {
						tip = statusStr + "\n" + task.Path
					}
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Row().Style(s.Gap(5), s.Align(s.Center), s.MinWidth(0)).Children(func() {
									ui.Box().Style(
										s.Width(7), s.Height(7), s.Radius(999), s.NoShrink(true),
										s.Background(taskStatusColor(task.Status)),
									)
									ui.Text(task.Title).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.SingleLine(true))
								})
								ui.Text(badgeStr).Style(s.FontSize(10), s.TextColor(taskStatusColor(task.Status)), s.NoWrap(true), styleTabular)
							})
							ui.Text(statusStr).Tooltip(tip).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), styleTabular)
							if task.Status == TaskRunning && task.Progress > 0 {
								ui.ProgressBar(task.Progress).Label(task.Title+"进度").Style(s.Width(s.Fill), s.Height(3), s.Radius(2))
							}
						})
					})
				}).RowHeight(50).
					RowStyle(styleTaskRow).
					Style(s.Grow(1), s.MinHeight(0))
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
