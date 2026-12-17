package main

import (
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/theme"
)

// petSoftBlue is the accent used for 桌宠 switches and selected motion chips.
var petSoftBlue = ui.Hex("#91CAFF")
var petSoftBlueHover = ui.Hex("#7EB6FF")

// petAccentTheme is a light theme whose Primary drives soft-blue switches.
var petAccentTheme = func() *ui.Theme {
	l := *theme.Default().Tokens(false)
	l.BgLayout, l.BgContainer, l.BgElevated = ui.Hex("#f9fafb"), ui.Hex("#ffffff"), ui.Hex("#ffffff")
	l.Primary, l.PrimaryHover, l.PrimaryActive = petSoftBlue, petSoftBlueHover, ui.Hex("#6AA8F5")
	l.PrimaryForeground = ui.Hex("#0f1115")
	l.Text = ui.Hex("#0f1115")
	d := *theme.Default().Tokens(true)
	d.Primary, d.PrimaryHover, d.PrimaryActive = petSoftBlue, petSoftBlueHover, ui.Hex("#6AA8F5")
	d.PrimaryForeground = ui.Hex("#0f1115")
	cfg := theme.NewConfig(l, d)
	applyHarnessSelection(cfg.Theme(false))
	return cfg.Theme(false)
}()

func (a *app) secPet(c *ui.Context) {
	a.cfg.ensurePet()
	c.SetTheme(petAccentTheme)

	ui.Row(c).AlignItems(ui.Center).Children(func() {
		display.Text(c, "桌宠", display.TextProps{Heading: 4})
		ui.Spacer(c)
		if action.Button(c, "编辑提示词", action.ButtonProps{Size: theme.Small, Variant: action.Text}).Clicked() {
			a.openPetPrompts()
		}
	})

	ui.Row(c).Gap(28).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Width(300).Shrink(0).Gap(14).Children(func() {
			on := a.cfg.Pet.Enabled
			setSwitchRow(c, "启用桌宠", "在提醒场景下浮出桌面；可拖动、滚轮改大小、右键关闭", &on)
			if on != a.cfg.Pet.Enabled {
				a.cfg.Pet.Enabled = on
				_ = saveConfig(a.cfg, a.cfgPath)
				if !on {
					a.petDismiss()
				}
			}
			away := a.cfg.petOnlyWhenAway()
			setSwitchRow(c, "仅在客户端隐藏或遮盖时提示", "主窗口可见并聚焦时不弹出桌宠", &away)
			if away != a.cfg.petOnlyWhenAway() {
				a.cfg.Pet.ShowWhenFocused = !away
				_ = saveConfig(a.cfg, a.cfgPath)
				a.syncPetWindow()
			}

			preview := layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined, Clickable: true}).
				Background(theme.TokensOf(c).BgElevated).Padding(20, 16)
			preview.Children(func() {
				ui.Column(c).Gap(8).AlignItems(ui.Center).Children(func() {
					bob := float32(0)
					if a.cfg.Pet.Enabled {
						bob = float32(math.Sin(float64(c.Now().UnixNano())/1e9*1.7)) * 3
					}
					stage := ui.Box(c).Size(petImageSize, petImageSize+8).Translate(0, bob)
					stage.Children(func() {
						a.drawPetPreview(c, a.petPreviewPose(c.Now()))
					})
				})
			})
			if preview.Clicked() {
				a.previewPetEntrance()
			}

			sel := a.cfg.petMotionIndex()
			prev := sel
			a.petMotionPicker(c, &sel)
			if sel != prev && sel >= 0 && sel < len(petMotions) {
				a.cfg.Pet.Motion = petMotions[sel]
				_ = saveConfig(a.cfg, a.cfgPath)
				a.previewPetEntrance()
			}

			if action.Button(c, "更换形象", action.ButtonProps{Size: theme.Small}).Clicked() {
				a.pickPetImage()
			}
		})

		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			for _, s := range petScenes {
				sc := s
				on := a.cfg.Pet.Scenes[sc.ID]
				row := layout.Block(c.Key("pet-scene-"+sc.ID), layout.BlockProps{Variant: layout.BlockBorderless, Clickable: true})
				row.Children(func() {
					setRow(c, sc.Label, "", func() {
						choice.Switch(c.Key("sw-"+sc.ID), &on, choice.SwitchProps{}).Label(sc.Label)
					})
				})
				if row.Clicked() {
					on = !on
				}
				if on != a.cfg.Pet.Scenes[sc.ID] {
					a.cfg.Pet.Scenes[sc.ID] = on
					_ = saveConfig(a.cfg, a.cfgPath)
				}
			}
		})
	})

	a.petPromptsModal(c)
}

func (a *app) drawPetPreview(c *ui.Context, pose petPose) {
	box := ui.Box(c).Size(petImageSize, petImageSize).
		Opacity(pose.opacity).Scale(pose.scale, pose.scale).Translate(pose.x, pose.y)
	box.Children(func() {
		if bmp := a.petBitmap(); bmp != nil {
			ui.Image(c, bmp).Size(petImageSize, petImageSize)
		} else {
			ui.Box(c).Fill().Radius(24).Background(petSoftBlue)
		}
	})
}

func (a *app) petPreviewPose(now time.Time) petPose {
	if a.petPreviewAt.IsZero() {
		return petPose{opacity: 1, scale: 1}
	}
	d := now.Sub(a.petPreviewAt)
	if d >= petAnimDur {
		return petPose{opacity: 1, scale: 1}
	}
	t := float32(d) / float32(petAnimDur)
	u := 1 - t
	t = 1 - u*u*u
	motion := a.cfg.Pet.Motion
	return petEntrancePose(motion, t)
}

func (a *app) previewPetEntrance() {
	a.petPreviewAt = time.Now()
}

func (a *app) petMotionPicker(c *ui.Context, selected *int) {
	tk := theme.TokensOf(c)
	track := ui.Row(c).Gap(4).Padding(3).Radius(tk.BorderRadiusLG).
		Background(tk.BgLayout).Border(1, tk.FillQuaternary)
	track.Children(func() {
		for i, label := range petMotions {
			i, label := i, label
			seg := ui.ButtonBase(c.Key("pet-motion-"+label)).
				Height(28).PaddingX(10).Radius(tk.BorderRadius).
				FontSize(12).FontWeight(500).Cursor(ui.CursorPointer)
			fg := tk.TextSecondary
			if i == *selected {
				fg = tk.Text
				seg.Background(petSoftBlue)
			} else if seg.Hovered() {
				fg = tk.Text
			}
			seg.TextColor(fg)
			seg.Children(func() {
				ui.Text(c, label).SingleLine()
			})
			if seg.Clicked() {
				*selected = i
			}
		}
	})
}

func (a *app) openPetPrompts() {
	a.cfg.ensurePet()
	a.petPromptDraft = map[string]string{}
	for _, s := range petScenes {
		a.petPromptDraft[s.ID] = a.cfg.Pet.Prompts[s.ID]
	}
	a.petPromptsOpen = true
}

func (a *app) petPromptsModal(c *ui.Context) {
	if !a.petPromptsOpen {
		return
	}
	if a.petPromptDraft == nil {
		a.openPetPrompts()
	}
	ok := feedback.Modal(c, &a.petPromptsOpen, feedback.ModalProps{
		Title:      "提示词",
		Width:      560,
		OkText:     "保存",
		CancelText: "取消",
	}, func() {
		ui.Column(c).Gap(12).Children(func() {
			for _, s := range petScenes {
				sc := s
				ui.Row(c.Key("prompt-"+sc.ID)).Gap(12).AlignItems(ui.Center).Children(func() {
					display.Text(c, sc.Label, display.TextProps{}).Width(120)
					v := a.petPromptDraft[sc.ID]
					field.Input(c.Key("in-"+sc.ID), &v, field.InputProps{
						Placeholder: sc.DefaultPrompt,
					}).Grow(1).Label(sc.Label + " 提示词")
					a.petPromptDraft[sc.ID] = v
				})
			}
		})
	})
	if ok {
		a.cfg.ensurePet()
		for _, s := range petScenes {
			text := strings.TrimSpace(a.petPromptDraft[s.ID])
			if text == "" {
				text = s.DefaultPrompt
			}
			a.cfg.Pet.Prompts[s.ID] = text
		}
		_ = saveConfig(a.cfg, a.cfgPath)
		a.petPromptsOpen = false
	}
}

func (a *app) pickPetImage() {
	if a.win == nil {
		return
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      a.win,
		Title:       "选择桌宠形象",
		ButtonLabel: "使用",
		Filters: []mygo.FileFilter{{
			Name:       "图片",
			Extensions: []string{"png", "jpg", "jpeg", "webp", "gif", "bmp"},
		}},
	})
	if err != nil || len(paths) == 0 {
		return
	}
	src := paths[0]
	dir := petCustomImageDir(a.dataDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		a.errText = "无法保存形象: " + err.Error()
		return
	}
	ext := strings.ToLower(filepath.Ext(src))
	if ext == "" {
		ext = ".jpg"
	}
	dst := filepath.Join(dir, "custom"+ext)
	if err := copyPetFile(src, dst); err != nil {
		a.errText = "无法保存形象: " + err.Error()
		return
	}
	a.cfg.Pet.ImagePath = dst
	_ = saveConfig(a.cfg, a.cfgPath)
	a.invalidatePetBitmap()
	a.previewPetEntrance()
}

func copyPetFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}
