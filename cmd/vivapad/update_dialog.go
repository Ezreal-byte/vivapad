package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/update"
	"vivapad/internal/buildinfo"
	"vivapad/internal/document"
	"vivapad/internal/updater"
)

const checkUpdatesCommand = "Check for Updates..."

var (
	copyDiagnosticsID   = tree.ID(page, "copy-diagnostics")
	checkUpdateID       = tree.ID(page, "check-update")
	downloadUpdateID    = tree.ID(page, "download-update")
	cancelUpdateID      = tree.ID(page, "cancel-update")
	installUpdateID     = tree.ID(page, "install-update")
	updateProgressID    = tree.ID(page, "update-progress")
	updateProjectID     = tree.ID(page, "update-project")
	updateIssuesID      = tree.ID(page, "update-issues")
	updateStatusID      = tree.ID(page, "update-status")
	updateAutoID        = tree.ID(page, "update-auto")
	updateChannelScope  = tree.Sub(page, tree.Name("update-channel"))
	downgradeContinueID = tree.ID(page, "update-downgrade-continue")
	downgradeCancelID   = tree.ID(page, "update-downgrade-cancel")
	autoInstallID       = tree.ID(page, "auto-update-install")
	autoLaterID         = tree.ID(page, "auto-update-later")
	updateBuildScope    = tree.Sub(page, tree.Name("update-build-info"))
)

type updateService interface {
	Check(context.Context) (*updater.Candidate, error)
	Prepare(context.Context, *updater.Candidate, func(updater.Progress)) (*updater.Prepared, error)
	Install(*updater.Prepared, func()) error
}

type updateUI struct {
	engine            updateService
	candidate         *updater.Candidate
	prepared          *updater.Prepared
	operation         *updateOperation
	err               error
	checked           bool
	copiedUntil       time.Time
	buildRows         []string
	restarting        bool
	approved          map[*document.Document]bool
	schedule          *updateSchedule
	autoPrompt        bool
	downgrade         bool
	downgradePrompt   bool
	downgradeApproved bool
}

func defaultUpdateChannel() string {
	if buildinfo.Channel == "beta" {
		return "beta"
	}
	return "stable"
}

type updateSchedule struct {
	timer *time.Timer
	due   atomic.Bool
	delay time.Duration
}

type updateResult struct {
	candidate *updater.Candidate
	prepared  *updater.Prepared
	err       error
}

type updateOperation struct {
	cancel                     context.CancelFunc
	download, quiet, automatic bool
	canceled                   bool
	mutex                      sync.Mutex
	progress                   updater.Progress
	result                     *updateResult
	abandoned                  bool
}

func (state *model) openUpdatePreferences() {
	state.preferencesOpen, state.preferencesPage = true, preferencesAboutPage
	state.preferencesNotice = ""
	state.openPrintPreferenceFields()
	state.syncAdminSaveCacheDraft()
	state.invalidator.Invalidate()
}

func (state *model) startUpdateAtLaunch() {
	state.beginUpdate(false, true, false)
}

func (state *model) startUpdate(download bool) {
	state.updates.autoPrompt = false
	state.beginUpdate(download, false, false)
}

func (state *model) selectUpdateChannel(channel string) {
	if channel == state.updateChannel || channel != "stable" && channel != "beta" {
		return
	}
	state.closeUpdates()
	state.updates.engine, state.updates.candidate = nil, nil
	state.updates.checked, state.updates.err = false, nil
	state.updates.downgrade, state.updates.downgradePrompt = false, false
	state.updateChannel = channel
	state.saveGeneralPreferences()
	state.startUpdate(false)
	if state.autoUpdate {
		state.startAutomaticUpdates(5 * time.Second)
	}
}

func (state *model) startAutomaticUpdates(delay time.Duration) {
	if !state.autoUpdate || state.independentWindow || state.closingAccepted {
		return
	}
	if current := state.updates.schedule; current != nil {
		current.timer.Stop()
	}
	schedule := &updateSchedule{delay: delay}
	schedule.timer = time.AfterFunc(delay, func() {
		schedule.due.Store(true)
		state.invalidator.Invalidate()
	})
	state.updates.schedule = schedule
}

func (state *model) stopAutomaticUpdates() {
	panel := &state.updates
	if schedule := panel.schedule; schedule != nil {
		schedule.timer.Stop()
		panel.schedule = nil
	}
	panel.autoPrompt = false
	if job := panel.operation; job != nil && job.automatic {
		job.canceled = true
		job.cancel()
	}
}

func (state *model) consumeScheduledUpdate() {
	schedule := state.updates.schedule
	if schedule == nil || !schedule.due.Swap(false) || !state.autoUpdate {
		return
	}
	state.startAutomaticUpdates(time.Hour)
	if state.updates.operation == nil && !state.updates.restarting {
		state.beginUpdate(false, true, true)
	}
}

func (state *model) beginUpdate(download, quiet, automatic bool) {
	panel := &state.updates
	if panel.operation != nil || panel.restarting || (download && (panel.candidate == nil || panel.prepared != nil)) {
		return
	}
	if panel.engine == nil {
		configDir := ""
		if state.preferencesPath != "" {
			configDir = filepath.Dir(state.preferencesPath)
		}
		feedURL, publicKey := buildinfo.UpdateSource(state.updateChannel)
		engine, err := updater.NewForChannel(configDir, buildinfo.Version, buildinfo.Channel, state.updateChannel, feedURL, publicKey, nil)
		if err != nil {
			if !quiet {
				panel.err = err
			}
			return
		}
		panel.engine = engine
	}
	panel.err = nil
	if !download && (!automatic || panel.prepared == nil) {
		panel.prepared.Close()
		panel.candidate, panel.prepared, panel.checked = nil, nil, false
		panel.autoPrompt = false
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &updateOperation{cancel: cancel, download: download, quiet: quiet, automatic: automatic}
	panel.operation = job
	engine, candidate := panel.engine, panel.candidate
	go func() {
		var result updateResult
		if download {
			result.prepared, result.err = engine.Prepare(ctx, candidate, func(progress updater.Progress) {
				job.mutex.Lock()
				job.progress = progress
				job.mutex.Unlock()
				state.invalidator.Invalidate()
			})
		} else {
			result.candidate, result.err = engine.Check(ctx)
		}
		if ctx.Err() != nil {
			result.prepared.Close()
			result = updateResult{err: ctx.Err()}
		}
		job.mutex.Lock()
		if job.abandoned {
			result.prepared.Close()
		} else {
			job.result = &result
		}
		job.mutex.Unlock()
		state.invalidator.Invalidate()
	}()
}

func (state *model) consumeUpdate() {
	panel := &state.updates
	job := panel.operation
	if job == nil {
		return
	}
	job.mutex.Lock()
	result := job.result
	job.mutex.Unlock()
	if result == nil {
		return
	}
	job.cancel()
	panel.operation = nil
	if job.canceled {
		result.prepared.Close()
		panel.err = context.Canceled
		return
	}
	if job.automatic && !job.download && panel.prepared != nil {
		if result.err != nil || result.candidate == nil || panel.candidate != nil && result.candidate.Version() == panel.candidate.Version() {
			return
		}
		panel.prepared.Close()
		panel.prepared, panel.autoPrompt = nil, false
	}
	panel.err = result.err
	if job.download {
		panel.prepared = result.prepared
		if job.automatic && state.autoUpdate && result.err == nil && result.prepared != nil {
			panel.autoPrompt = true
			state.notice = state.tr("Update ready; save your documents before restarting", "更新已准备就绪；重启前请保存文档")
		}
		return
	}
	panel.candidate, panel.checked = result.candidate, result.err == nil
	panel.downgrade = result.candidate != nil && result.candidate.IsDowngrade()
	if job.automatic && state.autoUpdate && result.candidate != nil {
		state.beginUpdate(true, true, true)
	} else if job.quiet && result.candidate != nil {
		state.notice = fmt.Sprintf(state.tr("VivaPad %s is available (Help > Check for Updates)", "VivaPad %s 可用（帮助 > 检查更新）"), result.candidate.Version())
	}
}

func (state *model) closeUpdates() {
	state.stopAutomaticUpdates()
	panel := &state.updates
	if job := panel.operation; job != nil {
		job.cancel()
		job.mutex.Lock()
		job.abandoned = true
		if job.result != nil {
			job.result.prepared.Close()
		}
		job.mutex.Unlock()
		panel.operation = nil
	}
	panel.prepared.Close()
	panel.prepared = nil
	panel.downgradePrompt = false
}

func (state *model) requestUpdateInstall() {
	panel := &state.updates
	if panel.prepared == nil || panel.engine == nil || state.closeWindow == nil || state.pendingClose >= 0 || panel.restarting || state.overlayModal() {
		return
	}
	if panel.downgrade && !panel.downgradeApproved {
		panel.downgradePrompt = true
		state.invalidator.Invalidate()
		return
	}
	panel.downgradeApproved, panel.downgradePrompt = false, false
	panel.autoPrompt = false
	panel.restarting = true
	panel.approved = make(map[*document.Document]bool)
	state.closePreferences()
	state.closeWindow()
	if panel.restarting && state.allowClose == nil && !state.closingAccepted {
		panel.restarting, panel.approved = false, nil
		state.openUpdatePreferences()
	}
}

func (state *model) finishUpdateInstall(allow func()) {
	panel := &state.updates
	err := panel.engine.Install(panel.prepared, func() {
		state.persistSession()
		allow()
	})
	panel.restarting, panel.approved = false, nil
	if err != nil {
		state.clearCloseSnapshot()
		panel.err = err
		state.openUpdatePreferences()
	}
}

func diagnosticRows() []string {
	info, _ := debug.ReadBuildInfo()
	details := helpBuildDetails(info, runtime.GOOS, runtime.GOARCH)
	commit := buildinfo.Commit
	if commit == "unknown" {
		commit = details.revision
	}
	return []string{"Version: " + buildinfo.Version + " (" + buildinfo.Channel + ")", "Platform: " + details.platform, "Build Commit: " + commit, "Go: " + runtime.Version(), "Viva: " + details.viva}
}

func (state *model) formatPlatformDisplay() string {
	osLabel := runtime.GOOS
	switch osLabel {
	case "darwin":
		osLabel = "macOS"
	case "windows":
		osLabel = "Windows"
	case "linux":
		osLabel = "Linux"
	}
	return osLabel + " · " + runtime.GOARCH
}

func (state *model) formatBuildCommitDisplay() string {
	info, _ := debug.ReadBuildInfo()
	details := helpBuildDetails(info, runtime.GOOS, runtime.GOARCH)
	commit := buildinfo.Commit
	if commit == "" || commit == "unknown" {
		commit = details.revision
	}
	if commit == "" || commit == "unknown" || commit == "Unavailable" {
		return state.tr("Development", "开发构建")
	}
	if len(commit) > 10 {
		commit = commit[:10]
	}
	return commit
}

func (state *model) paintUpdatePreferences(canvas *gfx.Canvas, body gfx.Rect) {
	panel, palette := &state.updates, state.palette()
	if panel.buildRows == nil {
		panel.buildRows = diagnosticRows()
	}
	if body.Height < 380 || body.Width < 460 {
		state.paintUpdatePreferencesCompact(canvas, body)
		return
	}
	surface := state.settingsColors()

	// 1. VivaPad Brand Identity Card
	downloading := panel.operation != nil && panel.operation.download
	heroH := float32(56)
	tileH := float32(40)
	rowH := float32(40)
	linkCardH := float32(52)
	if downloading || panel.candidate != nil {
		heroH, tileH, rowH, linkCardH = 50, 34, 34, 46
	}
	hero := state.settingsCard(canvas, body, heroH)
	badge := gfx.Rect{X: hero.bounds.X + 14, Y: hero.bounds.Y + (heroH-34)/2, Width: 34, Height: 34}
	canvas.Rounded(badge, 9, surface.brandBg)
	canvas.DrawIcon(codeIcon, badge.Inset(gfx.All(8)), surface.brandText)

	copyBase := state.tr("Copy Diagnostics", "复制诊断信息")
	copyLabel := copyBase
	if time.Now().Before(panel.copiedUntil) {
		copyLabel = state.tr("Copied", "已复制")
	}
	copyW := state.settingsButtonWidth(canvas, copyBase)
	copyBounds := gfx.Rect{X: hero.bounds.X + hero.bounds.Width - copyW - 14, Y: hero.bounds.Y + (heroH-28)/2, Width: copyW, Height: 28}
	titleX := badge.X + badge.Width + 12
	titleW := max(40, copyBounds.X-titleX-12)
	state.settingsLabel(canvas, "VivaPad", gfx.Rect{X: titleX, Y: hero.bounds.Y + max(6, (heroH-38)/2), Width: titleW, Height: 20}, palette.text, 15, gfx.WeightSemibold)
	state.interfaceLabel(canvas, state.tr("Lightweight native cross-platform text editor", "轻量极速的跨平台原生文本编辑器"), gfx.Rect{X: titleX, Y: hero.bounds.Y + max(26, (heroH-38)/2+20), Width: titleW, Height: 17}, palette.muted, 11)
	if state.settingsButton(canvas, copyDiagnosticsID, copyBounds, copyLabel, false) {
		state.copyDiagnosticsToClipboard()
	}

	// 2. Version & Runtime 2x2 Spec Grid Card
	body.Y += heroH + 8
	specCardH := tileH*2 + 24
	spec := state.settingsCard(canvas, body, specCardH)
	versionText := "v" + buildinfo.Version
	if buildinfo.Channel != "" && buildinfo.Channel != "stable" {
		versionText += " (" + buildinfo.Channel + ")"
	}
	tiles := [4]struct {
		icon      gfx.Icon
		label     string
		value     string
		hitLabel  string
		hitTarget gfx.ID
	}{
		{infoIcon, state.tr("Version", "版本"), versionText, panel.buildRows[0], updateBuildScope.At(0)},
		{windowIcon, state.tr("Platform", "运行平台"), state.formatPlatformDisplay(), panel.buildRows[1], updateBuildScope.At(1)},
		{codeIcon, state.tr("Build", "构建"), state.formatBuildCommitDisplay(), panel.buildRows[2], updateBuildScope.At(2)},
		{terminalIcon, state.tr("Runtime", "运行时"), runtime.Version(), panel.buildRows[3], updateBuildScope.At(3)},
	}
	tileColW := (spec.bounds.Width - 28 - 8) / 2
	for index, tile := range tiles {
		col := float32(index % 2)
		rowIdx := float32(index / 2)
		tr := gfx.Rect{
			X:      spec.bounds.X + 14 + col*(tileColW+8),
			Y:      spec.bounds.Y + 8 + rowIdx*(tileH+8),
			Width:  tileColW,
			Height: tileH,
		}
		canvas.Rounded(tr, 8, surface.tile)
		canvas.DrawIcon(tile.icon, gfx.Rect{X: tr.X + 10, Y: tr.Y + 6, Width: 11, Height: 11}, palette.muted)
		state.interfaceLabel(canvas, tile.label, gfx.Rect{X: tr.X + 25, Y: tr.Y + 4, Width: max(12, tr.Width-35), Height: 14}, palette.muted, 10)
		val := canvas.FitLine(tile.value, state.interfaceSize(11.5), gfx.WeightMedium, max(20, tr.Width-20))
		canvas.Label(val, gfx.Rect{X: tr.X + 10, Y: tr.Y + max(17, tileH-20), Width: max(20, tr.Width-20), Height: 17}, gfx.TextStyle{Size: state.interfaceSize(11.5), Color: palette.text, Weight: gfx.WeightMedium})
		canvas.HoverHint(page, tr, tile.hitLabel, tile.hitTarget)
		canvas.HitWithOptions(tile.hitTarget, tr, tile.hitLabel, gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true})
	}

	// 3. Software Update Card (exact height matching active state — zero awkward void)
	body.Y += specCardH + 8
	updateH := rowH*2 + 54
	if downloading {
		updateH = rowH*2 + 102
	} else if panel.candidate != nil {
		updateH = rowH*2 + 78
	}
	maxUpdateH := max(float32(128), body.Height-heroH-specCardH-linkCardH-24)
	if !downloading && panel.candidate == nil {
		updateH = min(updateH, maxUpdateH)
	} else {
		updateH = maxUpdateH
	}
	updateCard := state.settingsCard(canvas, body, updateH)
	state.paintUpdateControlsSpacious(canvas, updateCard, rowH)

	// 4. Project & Feedback Interactive Cards
	body.Y += updateH + 8
	linksCard := state.settingsCard(canvas, body, linkCardH)
	linkW := (linksCard.bounds.Width - 28 - 8) / 2
	linkItems := []struct {
		id       gfx.ID
		icon     gfx.Icon
		title    string
		subtitle string
		url      string
	}{
		{updateProjectID, codeIcon, state.tr("Project Home", "项目主页"), "GitHub · vivapad", projectPageURL},
		{updateIssuesID, sparklesIcon, state.tr("Issues", "问题反馈"), state.tr("Bug reports & feedback", "提交缺陷与改进建议"), projectPageURL + "/issues"},
	}
	for index, item := range linkItems {
		tilePad := float32(6)
		tile := gfx.Rect{
			X:      linksCard.bounds.X + 14 + float32(index)*(linkW+8),
			Y:      linksCard.bounds.Y + tilePad,
			Width:  linkW,
			Height: linkCardH - tilePad*2,
		}
		bg := surface.tile
		if canvas.Hovered() == item.id {
			bg = surface.tileHover
		}
		if canvas.FocusVisible() == item.id {
			canvas.RoundedBorder(tile, 8, 1, palette.accent, bg)
		} else {
			canvas.Rounded(tile, 8, bg)
		}
		canvas.DrawIcon(item.icon, gfx.Rect{X: tile.X + 10, Y: tile.Y + (tile.Height-14)/2, Width: 14, Height: 14}, palette.accent)
		canvas.DrawIcon(externalIcon, gfx.Rect{X: tile.X + tile.Width - 22, Y: tile.Y + (tile.Height-12)/2, Width: 12, Height: 12}, palette.muted)
		textX := tile.X + 30
		textW := max(20, tile.X+tile.Width-28-textX)
		if tile.Height < 38 {
			state.settingsLabel(canvas, item.title, gfx.Rect{X: textX, Y: tile.Y, Width: textW, Height: tile.Height}, palette.text, 12, gfx.WeightMedium)
		} else {
			state.settingsLabel(canvas, item.title, gfx.Rect{X: textX, Y: tile.Y + 4, Width: textW, Height: 17}, palette.text, 12, gfx.WeightMedium)
			state.interfaceLabel(canvas, item.subtitle, gfx.Rect{X: textX, Y: tile.Y + 21, Width: textW, Height: 14}, palette.muted, 10)
		}
		canvas.HitWithOptions(item.id, tile, item.title, gfx.HitOptions{Role: gfx.RoleButton})
		if canvas.Clicked(item.id) {
			state.openUpdateLink(item.url)
		}
	}
}

func (state *model) copyDiagnosticsToClipboard() {
	panel := &state.updates
	if err := app.SetClipboardText("VivaPad\n" + strings.Join(panel.buildRows, "\n")); err != nil {
		state.preferencesNotice = state.tr("Could not copy diagnostics", "无法复制诊断信息")
		return
	}
	state.preferencesNotice = ""
	panel.copiedUntil = time.Now().Add(1500 * time.Millisecond)
	time.AfterFunc(1500*time.Millisecond, state.invalidator.Invalidate)
	state.showToast(state.tr("Diagnostics copied", "已复制诊断信息"))
}

func (state *model) paintUpdatePreferencesCompact(canvas *gfx.Canvas, body gfx.Rect) {
	panel, palette := &state.updates, state.palette()
	cardHeight := max(float32(190), body.Height-42-8)
	build := state.settingsCard(canvas, gfx.Rect{X: body.X, Y: body.Y, Width: (body.Width - 10) * .44}, cardHeight)
	state.settingsLabel(canvas, state.tr("Build Information", "构建信息"), build.row(canvas, 0, 32), palette.text, 13, gfx.WeightSemibold)
	buildY := build.bounds.Y + 34
	buildStyle := gfx.TextStyle{Color: palette.muted, Size: state.interfaceSize(11)}
	for index, value := range panel.buildRows {
		if state.chineseUI {
			value = strings.NewReplacer("Version:", "版本：", "Platform:", "平台：", "Build Commit:", "构建提交：").Replace(value)
		}
		bounds := gfx.Rect{X: build.bounds.X + 12, Y: buildY, Width: build.bounds.Width - 24, Height: 18}
		id := updateBuildScope.At(index)
		if index == 0 {
			lineBounds := bounds
			display := value
			if state.chineseUI {
				display = strings.ReplaceAll(display, "(development)", "（开发版）")
			}
			lines := canvas.WrapLines(nil, display, buildStyle.Size, buildStyle.Weight, bounds.Width, 2)
			for _, line := range lines {
				canvas.Label(line, lineBounds, buildStyle)
				lineBounds.Y += lineBounds.Height
			}
			bounds.Height *= float32(len(lines))
			canvas.HoverHint(page, bounds, value, id)
		} else {
			canvas.LabelEllipsis(value, bounds, buildStyle, id)
		}
		canvas.HitWithOptions(id, bounds, value, gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true})
		buildY += bounds.Height
	}
	actionsTop := cardHeight - 36
	copyLabel := state.tr("Copy Diagnostics", "复制诊断信息")
	if time.Now().Before(panel.copiedUntil) {
		copyLabel = state.tr("Copied", "已复制")
	}
	copyBounds := settingsControl(build.row(canvas, actionsTop, cardHeight-actionsTop), state.settingsButtonWidth(canvas, state.tr("Copy Diagnostics", "复制诊断信息")), 26)
	if state.settingsButton(canvas, copyDiagnosticsID, copyBounds, copyLabel, false) {
		state.copyDiagnosticsToClipboard()
	}
	updateBounds := body
	updateBounds.X += build.bounds.Width + 10
	updateBounds.Width -= build.bounds.Width + 10
	state.paintUpdateControls(canvas, state.settingsCard(canvas, updateBounds, cardHeight), actionsTop)
	body.Y += cardHeight + 8
	links := state.settingsCard(canvas, body, 42).row(canvas, 0, 42)
	homeLabel, issuesLabel := state.tr("Project Home", "项目主页"), state.tr("Issues", "问题反馈")
	issues := settingsControl(links, state.settingsButtonWidth(canvas, issuesLabel), 26)
	linkSpace := links
	linkSpace.Width -= issues.Width + 6
	home := settingsControl(linkSpace, state.settingsButtonWidth(canvas, homeLabel), 26)
	state.settingsRowLabel(canvas, state.tr("Project Links", "项目链接"), links, home)
	if state.settingsButton(canvas, updateProjectID, home, homeLabel, false) {
		state.openUpdateLink(projectPageURL)
	}
	if state.settingsButton(canvas, updateIssuesID, issues, issuesLabel, false) {
		state.openUpdateLink(projectPageURL + "/issues")
	}
}

func (state *model) openUpdateLink(target string) {
	state.preferencesNotice = ""
	if err := app.OpenURL(target); err != nil {
		state.preferencesNotice = state.tr("Could not open the project link", "无法打开项目链接")
	}
}

func (state *model) paintAutomaticUpdatePrompt(canvas *gfx.Canvas, size gfx.Size) {
	panel := &state.updates
	if !panel.downgradePrompt && (!panel.autoPrompt || state.otherDialogOpen() || state.menuOpen >= 0) {
		return
	}
	palette := state.palette()
	cancelID, continueID := autoLaterID, autoInstallID
	title := state.tr("Update ready", "更新已准备就绪")
	message := state.tr("Save your open documents before installing and restarting.", "安装并重启前请保存打开的文档。")
	continueLabel := state.tr("Install & Restart", "安装并重启")
	if panel.downgradePrompt {
		cancelID, continueID = downgradeCancelID, downgradeContinueID
		title = state.tr("Confirm downgrade", "确认降级")
		message = state.tr("This channel has an older version. Installing it may not support newer settings or files.", "此渠道版本较旧，安装后可能不支持较新版本的设置或文件。")
		continueLabel = state.tr("Downgrade & Restart", "降级并重启")
	}
	cancelLabel := state.tr("Later", "稍后")
	if panel.downgradePrompt {
		cancelLabel = state.tr("Cancel", "取消")
	}
	canvas.SetEscapeTarget(cancelID)
	canvas.PushLayer(5)
	canvas.Fill(gfx.Rect{Width: size.Width, Height: size.Height}, gfx.RGBA(0, 0, 0, 0.30))
	canvas.HitWithOptions(dialogBackdropID, gfx.Rect{Width: size.Width, Height: size.Height}, title, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
	width := min(float32(440), size.Width-32)
	height := float32(170)
	x, y := (size.Width-width)/2, (size.Height-height)/2
	box := gfx.Rect{X: x, Y: y, Width: width, Height: height}
	canvas.RoundedBorder(box, 6, 1, palette.border, palette.popup)
	state.interfaceLabel(canvas, title, gfx.Rect{X: x + 18, Y: y + 16, Width: width - 36, Height: 26}, palette.text, 15)
	for index, line := range canvas.WrapLines(nil, message, state.interfaceSize(12), gfx.WeightRegular, width-36, 2) {
		state.interfaceLabel(canvas, line, gfx.Rect{X: x + 18, Y: y + 51 + float32(index)*20, Width: width - 36, Height: 20}, palette.muted, 12)
	}
	later := gfx.Rect{X: x + width - 250, Y: y + height - 47, Width: 88, Height: 29}
	install := gfx.Rect{X: x + width - 154, Y: later.Y, Width: 136, Height: 29}
	for _, action := range []struct {
		id     gfx.ID
		bounds gfx.Rect
		label  string
	}{
		{cancelID, later, cancelLabel},
		{continueID, install, continueLabel},
	} {
		canvas.Border(action.bounds, 1, palette.border, palette.toolbar)
		canvas.LabelCenter(canvas.FitLine(action.label, state.interfaceSize(12), gfx.WeightRegular, action.bounds.Width-8), action.bounds, gfx.TextStyle{Size: state.interfaceSize(12), Color: palette.text})
		if !hitButton(canvas, action.id, action.bounds, action.label) {
			continue
		}
		panel.autoPrompt, panel.downgradePrompt = false, false
		if action.id == downgradeContinueID {
			panel.downgradeApproved = true
		}
		if action.id == continueID {
			state.requestUpdateInstall()
		}
	}
	canvas.PopLayer()
}

func (state *model) paintUpdateControlsSpacious(canvas *gfx.Canvas, card settingsCard, rowH float32) {
	panel, palette := &state.updates, state.palette()
	surface := state.settingsColors()
	channelLabels := []string{state.tr("Stable", "正式版"), "Beta"}
	selectedChannel := 0
	if state.updateChannel == "beta" {
		selectedChannel = 1
	}
	if selected := state.settingsSegments(canvas, card.row(canvas, 0, rowH), state.tr("Update channel", "更新渠道"), updateChannelScope, channelLabels, channelLabels, selectedChannel); selected >= 0 {
		state.selectUpdateChannel([]string{"stable", "beta"}[selected])
		return
	}
	if state.paintPreferenceToggle(canvas, updateAutoID, card.row(canvas, rowH, rowH), state.tr("Automatic updates", "自动更新"),
		state.tr("Check after five seconds and hourly; ask before installation", "启动五秒后及每小时检查；安装前确认"), state.autoUpdate) {
		state.autoUpdate = !state.autoUpdate
		state.saveGeneralPreferences()
		if state.autoUpdate {
			state.startAutomaticUpdates(5 * time.Second)
		} else {
			state.stopAutomaticUpdates()
		}
	}

	statusArea := card.row(canvas, rowH*2, card.bounds.Height-rowH*2)
	status := state.updateStatus()
	lineH := max(float32(17), state.interfaceSize(14))
	job := panel.operation
	managed := errors.Is(panel.err, update.ErrManagedExternally)

	buttonID, buttonLabel, emphasis := checkUpdateID, state.tr("Check for Updates", "立即检查更新"), true
	switch {
	case job != nil:
		buttonID, buttonLabel, emphasis = cancelUpdateID, state.tr("Cancel", "取消"), false
	case panel.prepared != nil && !managed:
		buttonID, buttonLabel = installUpdateID, state.tr("Install & Restart", "安装并重启")
	case panel.candidate != nil && !managed:
		buttonID, buttonLabel = downloadUpdateID, state.tr("Download Update", "下载更新")
	}

	// Inline single-row layout when neither downloading nor showing package delta badge
	if !(job != nil && job.download) && panel.candidate == nil {
		button := settingsControl(statusArea, state.settingsButtonWidth(canvas, buttonLabel), 28)
		textW := max(40, button.X-statusArea.X-12)
		top := statusArea.Y + max(4, (statusArea.Height-34)/2)
		state.settingsLabel(canvas, state.tr("Check for updates", "检查更新"), gfx.Rect{X: statusArea.X, Y: top, Width: textW, Height: 18}, palette.text, 13, gfx.WeightMedium)
		statusBounds := gfx.Rect{X: statusArea.X, Y: top + 18, Width: textW, Height: 16}
		state.interfaceLabel(canvas, status, statusBounds, palette.muted, 11)
		canvas.HoverHint(page, statusBounds, status, updateStatusID)
		canvas.HitWithOptions(updateStatusID, statusBounds, status, gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true})
		if !state.settingsButton(canvas, buttonID, button, buttonLabel, emphasis) {
			return
		}
		switch buttonID {
		case cancelUpdateID:
			job.canceled = true
			job.cancel()
		case installUpdateID:
			state.requestUpdateInstall()
		case checkUpdateID:
			state.startUpdate(false)
		}
		return
	}

	style := gfx.TextStyle{Color: palette.text, Size: state.interfaceSize(11.5), Weight: gfx.WeightMedium}
	statusBounds := gfx.Rect{X: statusArea.X, Y: statusArea.Y + 8, Width: statusArea.Width, Height: lineH}
	lines := canvas.WrapLines(nil, status, style.Size, style.Weight, statusBounds.Width, 2)
	statusRows := max(1, len(lines))
	statusBounds.Height = float32(statusRows) * lineH
	for index, line := range lines {
		canvas.Label(line, gfx.Rect{X: statusBounds.X, Y: statusBounds.Y + float32(index)*lineH, Width: statusBounds.Width, Height: lineH}, style)
	}
	canvas.HoverHint(page, statusBounds, status, updateStatusID)
	canvas.HitWithOptions(updateStatusID, statusBounds, status, gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true})

	progressTop := statusBounds.Y + statusBounds.Height + 4
	if job != nil && job.download {
		job.mutex.Lock()
		progress := job.progress
		job.mutex.Unlock()
		state.interfaceLabel(canvas, fmt.Sprintf("%s / %s", updateSize(progress.Done), updateSize(progress.Total)), gfx.Rect{X: statusArea.X, Y: progressTop, Width: statusArea.Width, Height: 16}, palette.muted, 10.5)
		bar := gfx.Rect{X: statusArea.X, Y: progressTop + 18, Width: statusArea.Width, Height: 5}
		canvas.Rounded(bar, 2.5, surface.border)
		if progress.Total > 0 {
			bar.Width *= max(0, min(1, float32(progress.Done)/float32(progress.Total)))
			canvas.Rounded(bar, 2.5, surface.toggleOn)
		}
		canvas.HitWithOptions(updateProgressID, gfx.Rect{X: statusArea.X, Y: progressTop, Width: statusArea.Width, Height: 24}, fmt.Sprintf("%d / %d", progress.Done, progress.Total), gfx.HitOptions{Role: gfx.RoleProgressBar, SkipFocus: true})
	} else if candidate := panel.candidate; candidate != nil {
		text := fmt.Sprintf(state.tr("Full package %s", "全量包 %s"), updateSize(candidate.FullSize()))
		if candidate.PatchFrom() != "" {
			text = fmt.Sprintf(state.tr("Delta %s · Full %s", "增量 %s · 全量 %s"), updateSize(candidate.PatchSize()), updateSize(candidate.FullSize()))
		}
		badge := gfx.Rect{X: statusArea.X, Y: progressTop, Width: min(statusArea.Width, canvas.TextWidth(text, state.interfaceSize(10.5))+16), Height: 22}
		canvas.Rounded(badge, 6, surface.tile)
		state.interfaceLabel(canvas, text, badge.Inset(gfx.Insets{Left: 8, Right: 8}), palette.accent, 10.5)
	}

	actions := gfx.Rect{X: statusArea.X, Y: card.bounds.Y + card.bounds.Height - 34, Width: statusArea.Width, Height: 28}
	button := settingsControl(actions, state.settingsButtonWidth(canvas, buttonLabel), 28)
	if job == nil && panel.candidate != nil && !managed {
		secondaryLabel := state.tr("Check Again", "重新检查")
		secondaryRow := actions
		secondaryRow.Width -= button.Width + 8
		secondary := settingsControl(secondaryRow, state.settingsButtonWidth(canvas, secondaryLabel), 28)
		if state.settingsButton(canvas, checkUpdateID, secondary, secondaryLabel, false) {
			state.startUpdate(false)
			return
		}
	}
	if !state.settingsButton(canvas, buttonID, button, buttonLabel, emphasis) {
		return
	}
	switch buttonID {
	case cancelUpdateID:
		job.canceled = true
		job.cancel()
	case installUpdateID:
		state.requestUpdateInstall()
	case downloadUpdateID:
		state.startUpdate(true)
	case checkUpdateID:
		state.startUpdate(false)
	}
}

func (state *model) paintUpdateControls(canvas *gfx.Canvas, card settingsCard, actionsTop float32) {
	panel, palette := &state.updates, state.palette()
	row := func(top, height float32) gfx.Rect {
		return gfx.Rect{X: card.bounds.X + 12, Y: card.bounds.Y + top, Width: card.bounds.Width - 24, Height: height}
	}
	compact := card.bounds.Height < 210
	headingH, segH, autoH := float32(34), float32(36), float32(36)
	if compact {
		headingH, segH, autoH = 26, 32, 30
	}
	state.settingsLabel(canvas, state.tr("Software Update", "软件更新"), row(0, headingH), palette.text, 13, gfx.WeightSemibold)
	channelLabels := []string{state.tr("Stable", "正式版"), "Beta"}
	selectedChannel := 0
	if state.updateChannel == "beta" {
		selectedChannel = 1
	}
	if selected := state.settingsSegments(canvas, card.row(canvas, headingH, segH), state.tr("Channel", "渠道"), updateChannelScope, channelLabels, channelLabels, selectedChannel); selected >= 0 {
		state.selectUpdateChannel([]string{"stable", "beta"}[selected])
		return
	}
	autoTop := headingH + segH + 2
	if state.paintPreferenceToggle(canvas, updateAutoID, card.row(canvas, autoTop, autoH), state.tr("Automatic updates", "自动更新"),
		state.tr("Check after five seconds and hourly; ask before installation", "启动五秒后及每小时检查；安装前确认"), state.autoUpdate) {
		state.autoUpdate = !state.autoUpdate
		state.saveGeneralPreferences()
		if state.autoUpdate {
			state.startAutomaticUpdates(5 * time.Second)
		} else {
			state.stopAutomaticUpdates()
		}
	}
	status := state.updateStatus()
	lineH := max(float32(18), state.interfaceSize(15))
	statusTop := autoTop + autoH + 4
	statusBounds := row(statusTop, lineH*2)
	style := gfx.TextStyle{Color: palette.text, Size: state.interfaceSize(11)}
	lines := canvas.WrapLines(nil, status, style.Size, style.Weight, statusBounds.Width, 2)
	statusRows := max(1, len(lines))
	statusBounds.Height = float32(statusRows) * lineH
	for index, line := range lines {
		canvas.Label(line, row(statusTop+float32(index)*lineH, lineH), style)
	}
	canvas.HoverHint(page, statusBounds, status, updateStatusID)
	canvas.HitWithOptions(updateStatusID, statusBounds, status, gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true})
	progressTop := statusTop + float32(statusRows)*lineH + 2
	job := panel.operation
	if job != nil && job.download {
		job.mutex.Lock()
		progress := job.progress
		job.mutex.Unlock()
		bar := row(progressTop+20, 5)
		canvas.Rounded(bar, 2.5, palette.border)
		if progress.Total > 0 {
			bar.Width *= max(0, min(1, float32(progress.Done)/float32(progress.Total)))
			canvas.Rounded(bar, 2.5, palette.accent)
		}
		state.interfaceLabel(canvas, fmt.Sprintf("%s / %s", updateSize(progress.Done), updateSize(progress.Total)), row(progressTop, 16), palette.muted, 10)
		canvas.HitWithOptions(updateProgressID, row(progressTop, 25), fmt.Sprintf("%d / %d", progress.Done, progress.Total), gfx.HitOptions{Role: gfx.RoleProgressBar, SkipFocus: true})
	} else if candidate := panel.candidate; candidate != nil {
		text := fmt.Sprintf(state.tr("Full package %s", "全量包 %s"), updateSize(candidate.FullSize()))
		if candidate.PatchFrom() != "" {
			text = fmt.Sprintf(state.tr("Delta %s vs Full %s", "增量 %s · 全量 %s"), updateSize(candidate.PatchSize()), updateSize(candidate.FullSize()))
		}
		badge := row(progressTop+2, 24)
		badge.Width = min(badge.Width, canvas.TextWidth(text, state.interfaceSize(10))+16)
		canvas.Rounded(badge, 12, palette.selectedRow)
		state.interfaceLabel(canvas, text, badge.Inset(gfx.Insets{Left: 8, Right: 8}), palette.accent, 10)
	}
	actions := card.row(canvas, actionsTop, card.bounds.Height-actionsTop)
	buttonID, buttonLabel, emphasis := checkUpdateID, state.tr("Check for Updates", "立即检查更新"), true
	managed := errors.Is(panel.err, update.ErrManagedExternally)
	switch {
	case job != nil:
		buttonID, buttonLabel, emphasis = cancelUpdateID, state.tr("Cancel", "取消"), false
	case panel.prepared != nil && !managed:
		buttonID, buttonLabel = installUpdateID, state.tr("Install & Restart", "安装并重启")
	case panel.candidate != nil && !managed:
		buttonID, buttonLabel = downloadUpdateID, state.tr("Download Update", "下载更新")
	}
	button := settingsControl(actions, state.settingsButtonWidth(canvas, buttonLabel), 26)
	if job == nil && panel.candidate != nil && !managed {
		secondaryLabel := state.tr("Check Again", "重新检查")
		secondaryRow := actions
		secondaryRow.Width -= button.Width + 6
		secondary := settingsControl(secondaryRow, state.settingsButtonWidth(canvas, secondaryLabel), 26)
		if state.settingsButton(canvas, checkUpdateID, secondary, secondaryLabel, false) {
			state.startUpdate(false)
			return
		}
	}
	if !state.settingsButton(canvas, buttonID, button, buttonLabel, emphasis) {
		return
	}
	switch buttonID {
	case cancelUpdateID:
		job.canceled = true
		job.cancel()
	case installUpdateID:
		state.requestUpdateInstall()
	case downloadUpdateID:
		state.startUpdate(true)
	case checkUpdateID:
		state.startUpdate(false)
	}
}

func (state *model) updateStatus() string {
	panel := &state.updates
	if job := panel.operation; job != nil {
		if !job.download {
			return state.tr("Checking…", "正在检查…")
		}
		job.mutex.Lock()
		progress := job.progress
		job.mutex.Unlock()
		if progress.Applying {
			return state.tr("Applying delta patch…", "正在应用增量补丁…")
		}
		if progress.Full {
			return state.tr("Downloading full package…", "正在下载全量包…")
		}
		return state.tr("Downloading update…", "正在下载更新…")
	}
	switch {
	case errors.Is(panel.err, context.Canceled):
		return state.tr("Update canceled", "已取消更新")
	case errors.Is(panel.err, updater.ErrNotConfigured):
		return state.tr("No signed feed for this build", "此构建未配置签名更新源")
	case errors.Is(panel.err, update.ErrSignature):
		return state.tr("Update signature rejected", "更新签名验证失败")
	case errors.Is(panel.err, update.ErrManagedExternally):
		return state.tr("Use your system package manager", "请使用系统包管理器更新")
	case panel.err != nil:
		return state.tr("Update failed: ", "更新失败：") + panel.err.Error()
	case panel.prepared != nil:
		if panel.prepared.FellBack() {
			return state.tr("Full package ready to install", "全量包已准备就绪")
		}
		return state.tr("Ready to install", "已准备就绪")
	case panel.candidate != nil:
		return fmt.Sprintf(state.tr("Version %s is available", "版本 %s 可用"), panel.candidate.Version())
	case panel.checked:
		return state.tr("You’re up to date", "已是最新版本")
	default:
		return state.tr("Not checked yet", "尚未检查更新")
	}
}

func updateSize(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	if size < 1<<20 {
		return fmt.Sprintf("%.1f KiB", float64(size)/1024)
	}
	return fmt.Sprintf("%.1f MiB", float64(size)/(1<<20))
}
