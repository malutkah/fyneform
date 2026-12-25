package fyneform

import com.intellij.execution.configurations.GeneralCommandLine
import com.intellij.execution.util.ExecUtil
import com.intellij.openapi.actionSystem.ActionUpdateThread
import com.intellij.openapi.actionSystem.AnAction
import com.intellij.openapi.actionSystem.AnActionEvent
import com.intellij.openapi.actionSystem.CommonDataKeys
import com.intellij.openapi.fileEditor.FileEditorManager
import com.intellij.openapi.progress.ProgressIndicator
import com.intellij.openapi.progress.ProgressManager
import com.intellij.openapi.progress.Task
import com.intellij.openapi.project.DumbAware
import com.intellij.openapi.project.Project
import com.intellij.openapi.ui.InputValidator
import com.intellij.openapi.ui.Messages
import com.intellij.openapi.vfs.LocalFileSystem
import com.intellij.openapi.vfs.VirtualFile

/** New → Fyne-Formular: runs `fyneform new` in the chosen folder and opens the designer. */
class NewFormAction : AnAction(), DumbAware {
    override fun getActionUpdateThread() = ActionUpdateThread.BGT

    override fun update(e: AnActionEvent) {
        e.presentation.isEnabledAndVisible = e.project != null && folder(e) != null
    }

    private fun folder(e: AnActionEvent): VirtualFile? {
        val f = e.getData(CommonDataKeys.VIRTUAL_FILE) ?: return null
        return if (f.isDirectory) f else f.parent
    }

    override fun actionPerformed(e: AnActionEvent) {
        val project = e.project ?: return
        val dir = folder(e) ?: return
        val name = Messages.showInputDialog(
            project, "Name des Formulars, ein Go-Typ wie MainForm oder SettingsForm:", "Neues Fyne-Formular",
            null, "MainForm", IdentValidator
        ) ?: return
        val bin = FyneSettings.binary() ?: return Messages.showErrorDialog(
            project, "Das Programm fyneform wurde nicht gefunden. Installiere es mit „go install ./cmd/fyneform“.", "Fyne Designer"
        )
        val cmd = GeneralCommandLine(bin.path, "new", "-package", packageOf(dir), name, dir.path)
            .withParentEnvironmentType(GeneralCommandLine.ParentEnvironmentType.CONSOLE)
        val out = ProgressManager.getInstance().runProcessWithProgressSynchronously<com.intellij.execution.process.ProcessOutput, Exception>(
            { ExecUtil.execAndGetOutput(cmd) }, "Formular anlegen", false, project
        )
        if (out.exitCode != 0) {
            return Messages.showErrorDialog(project, out.stderr.ifBlank { out.stdout }.trim(), "Formular nicht angelegt")
        }
        dir.refresh(false, false)
        val created = LocalFileSystem.getInstance().refreshAndFindFileByPath(out.stdout.trim()) ?: return
        FileEditorManager.getInstance(project).openFile(created, true)
        goModTidy(project, dir)
    }

    /** The generated code imports Fyne packages the module may not list yet (dialog needs more): tidy it. */
    private fun goModTidy(project: Project, dir: VirtualFile) {
        var mod: VirtualFile? = dir
        while (mod != null && mod.findChild("go.mod") == null) mod = mod.parent
        val root = mod ?: return // no module yet: nothing to tidy
        object : Task.Backgroundable(project, "go mod tidy", false) {
            override fun run(indicator: ProgressIndicator) {
                val cmd = GeneralCommandLine("go", "mod", "tidy").withWorkDirectory(root.path)
                    .withParentEnvironmentType(GeneralCommandLine.ParentEnvironmentType.CONSOLE)
                val out = try {
                    ExecUtil.execAndGetOutput(cmd)
                } catch (e: Exception) {
                    return notify(project, "go mod tidy lief nicht: ${e.message}")
                }
                if (out.exitCode != 0) notify(project, "go mod tidy ist fehlgeschlagen:\n" + out.stderr.ifBlank { out.stdout }.trim())
                root.refresh(true, false)
            }
        }.queue()
    }

    /** The package of the Go files already in dir, so the form fits in; main for an empty folder. */
    private fun packageOf(dir: VirtualFile): String {
        for (f in dir.children) {
            if (f.extension != "go" || f.name.endsWith("_test.go")) continue
            val m = Regex("""(?m)^package\s+(\w+)""").find(String(f.contentsToByteArray()))
            if (m != null) return m.groupValues[1]
        }
        return "main"
    }

    private object IdentValidator : InputValidator {
        override fun checkInput(s: String) = Regex("[A-Za-z_][A-Za-z0-9_]*").matches(s)
        override fun canClose(s: String) = checkInput(s)
    }
}
