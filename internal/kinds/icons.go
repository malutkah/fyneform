package kinds

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// themeIcons are Fyne's built-in icons, in the order the theme declares them (grouped by topic).
var themeIcons = []struct {
	Name string
	Fn   func() fyne.Resource
}{
	{"cancel", theme.CancelIcon},
	{"confirm", theme.ConfirmIcon},
	{"delete", theme.DeleteIcon},
	{"search", theme.SearchIcon},
	{"searchReplace", theme.SearchReplaceIcon},
	{"menu", theme.MenuIcon},
	{"menuExpand", theme.MenuExpandIcon},
	{"checkButton", theme.CheckButtonIcon},
	{"checkButtonChecked", theme.CheckButtonCheckedIcon},
	{"checkButtonFill", theme.CheckButtonFillIcon},
	{"radioButton", theme.RadioButtonIcon},
	{"radioButtonChecked", theme.RadioButtonCheckedIcon},
	{"radioButtonFill", theme.RadioButtonFillIcon},
	{"contentAdd", theme.ContentAddIcon},
	{"contentRemove", theme.ContentRemoveIcon},
	{"contentClear", theme.ContentClearIcon},
	{"contentCut", theme.ContentCutIcon},
	{"contentCopy", theme.ContentCopyIcon},
	{"contentPaste", theme.ContentPasteIcon},
	{"contentRedo", theme.ContentRedoIcon},
	{"contentUndo", theme.ContentUndoIcon},
	{"colorAchromatic", theme.ColorAchromaticIcon},
	{"colorChromatic", theme.ColorChromaticIcon},
	{"colorPalette", theme.ColorPaletteIcon},
	{"document", theme.DocumentIcon},
	{"documentCreate", theme.DocumentCreateIcon},
	{"documentPrint", theme.DocumentPrintIcon},
	{"documentSave", theme.DocumentSaveIcon},
	{"moreHorizontal", theme.MoreHorizontalIcon},
	{"moreVertical", theme.MoreVerticalIcon},
	{"info", theme.InfoIcon},
	{"question", theme.QuestionIcon},
	{"warning", theme.WarningIcon},
	{"error", theme.ErrorIcon},
	{"brokenImage", theme.BrokenImageIcon},
	{"file", theme.FileIcon},
	{"fileApplication", theme.FileApplicationIcon},
	{"fileAudio", theme.FileAudioIcon},
	{"fileImage", theme.FileImageIcon},
	{"fileText", theme.FileTextIcon},
	{"fileVideo", theme.FileVideoIcon},
	{"folder", theme.FolderIcon},
	{"folderNew", theme.FolderNewIcon},
	{"folderOpen", theme.FolderOpenIcon},
	{"help", theme.HelpIcon},
	{"history", theme.HistoryIcon},
	{"home", theme.HomeIcon},
	{"settings", theme.SettingsIcon},
	{"mailAttachment", theme.MailAttachmentIcon},
	{"mailCompose", theme.MailComposeIcon},
	{"mailForward", theme.MailForwardIcon},
	{"mailReply", theme.MailReplyIcon},
	{"mailReplyAll", theme.MailReplyAllIcon},
	{"mailSend", theme.MailSendIcon},
	{"mediaMusic", theme.MediaMusicIcon},
	{"mediaPhoto", theme.MediaPhotoIcon},
	{"mediaVideo", theme.MediaVideoIcon},
	{"mediaFastForward", theme.MediaFastForwardIcon},
	{"mediaFastRewind", theme.MediaFastRewindIcon},
	{"mediaPause", theme.MediaPauseIcon},
	{"mediaPlay", theme.MediaPlayIcon},
	{"mediaRecord", theme.MediaRecordIcon},
	{"mediaReplay", theme.MediaReplayIcon},
	{"mediaSkipNext", theme.MediaSkipNextIcon},
	{"mediaSkipPrevious", theme.MediaSkipPreviousIcon},
	{"mediaStop", theme.MediaStopIcon},
	{"moveDown", theme.MoveDownIcon},
	{"moveUp", theme.MoveUpIcon},
	{"navigateBack", theme.NavigateBackIcon},
	{"navigateNext", theme.NavigateNextIcon},
	{"menuDropDown", theme.MenuDropDownIcon},
	{"menuDropUp", theme.MenuDropUpIcon},
	{"viewFullScreen", theme.ViewFullScreenIcon},
	{"viewRestore", theme.ViewRestoreIcon},
	{"viewRefresh", theme.ViewRefreshIcon},
	{"zoomFit", theme.ZoomFitIcon},
	{"zoomIn", theme.ZoomInIcon},
	{"zoomOut", theme.ZoomOutIcon},
	{"visibility", theme.VisibilityIcon},
	{"visibilityOff", theme.VisibilityOffIcon},
	{"volumeDown", theme.VolumeDownIcon},
	{"volumeMute", theme.VolumeMuteIcon},
	{"volumeUp", theme.VolumeUpIcon},
	{"computer", theme.ComputerIcon},
	{"desktop", theme.DesktopIcon},
	{"download", theme.DownloadIcon},
	{"storage", theme.StorageIcon},
	{"upload", theme.UploadIcon},
	{"account", theme.AccountIcon},
	{"calendar", theme.CalendarIcon},
	{"login", theme.LoginIcon},
	{"logout", theme.LogoutIcon},
	{"list", theme.ListIcon},
	{"grid", theme.GridIcon},
	{"windowClose", theme.WindowCloseIcon},
	{"windowMaximize", theme.WindowMaximizeIcon},
	{"windowMinimize", theme.WindowMinimizeIcon},
}

// IconSVG is a theme icon for the designer's picker.
type IconSVG struct {
	Name string `json:"name"`
	SVG  string `json:"svg"`
}

// Icons lists all theme icons with their SVG source.
func Icons() []IconSVG {
	out := make([]IconSVG, len(themeIcons))
	for i, ic := range themeIcons {
		out[i] = IconSVG{ic.Name, string(ic.Fn().Content())}
	}
	return out
}
