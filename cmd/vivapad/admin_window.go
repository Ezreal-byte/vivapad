package main

const (
	administratorWindowCommand = "Open as Administrator"
	administratorLaunchFlag    = "--run-as-administrator"
)

func (state *model) openAsAdministrator() {
	doc := state.space.Current()
	if doc == nil || doc.Path == "" {
		state.notice = state.tr("Save the file before opening it as administrator", "请先保存文件，再以管理员身份打开")
		return
	}
	if doc.Dirty() {
		state.notice = state.tr("Save unsaved changes before opening as administrator", "请先保存未保存的修改，再以管理员身份打开")
		return
	}
	if err := doc.CheckDiskPath(); err != nil {
		state.notice = err.Error()
		return
	}
	launch := state.launchAdministrator
	if launch == nil {
		launch = func(path string) error { return launchVivaPadAdminWindow(path) }
	}
	if err := launch(doc.Path); err != nil {
		state.notice = state.tr("Administrator launch canceled or failed: ", "管理员启动已取消或失败：") + err.Error()
		return
	}
	state.notice = state.tr("Opened file in an administrator window", "已在管理员窗口中打开文件")
}
