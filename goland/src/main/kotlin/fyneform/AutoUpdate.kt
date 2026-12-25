package fyneform

import com.intellij.execution.configurations.GeneralCommandLine
import com.intellij.execution.util.ExecUtil
import com.intellij.ide.plugins.PluginManagerCore
import com.intellij.notification.NotificationGroupManager
import com.intellij.notification.NotificationType
import com.intellij.openapi.application.ApplicationActivationListener
import com.intellij.openapi.application.ApplicationManager
import com.intellij.openapi.extensions.PluginId
import com.intellij.openapi.fileEditor.FileEditorManager
import com.intellij.openapi.project.Project
import com.intellij.openapi.project.ProjectManager
import com.intellij.openapi.startup.ProjectActivity
import com.intellij.openapi.updateSettings.impl.UpdateChecker
import com.intellij.openapi.updateSettings.impl.UpdateSettingsProvider
import com.intellij.openapi.util.Key
import com.intellij.openapi.vfs.LocalFileSystem
import com.intellij.openapi.vfs.VfsUtil
import com.intellij.openapi.wm.IdeFrame
import com.intellij.util.text.VersionComparatorUtil
import java.io.File
import java.util.concurrent.atomic.AtomicReference

/** `gradle publishLocal` puts new plugin versions here; GoLand reads it like any plugin repository. */
private val repository = File(System.getProperty("user.home"), ".fyneform/goland/updatePlugins.xml")

class LocalPluginRepository : UpdateSettingsProvider {
    override fun getPluginRepositories(): List<String> =
        if (repository.exists()) listOf(repository.toPath().toUri().toString()) else emptyList()
}

class UpdateOnProjectOpen : ProjectActivity {
    override suspend fun execute(project: Project) = update(project)
}

/** A new fyneform or plugin is installed outside the IDE, so coming back to the IDE is the moment to look. */
class UpdateOnActivation : ApplicationActivationListener {
    override fun applicationActivated(ideFrame: IdeFrame) {
        ProjectManager.getInstance().openProjects.forEach(::update)
    }
}

private fun update(project: Project) {
    ApplicationManager.getApplication().executeOnPooledThread {
        checkPlugin()
        val bin = FyneSettings.binary() ?: return@executeOnPooledThread
        regenerate(project, bin)
        ApplicationManager.getApplication().invokeLater({
            FileEditorManager.getInstance(project).allEditors.filterIsInstance<DesignerEditor>().forEach { it.restartIfOutdated(bin) }
        }, project.disposed)
    }
}

private val generatedWith = Key.create<Long>("fyneform.generatedWith")

/** Brings the generated code of every form up to date, once per project and version of fyneform. */
private fun regenerate(project: Project, bin: File) {
    val dir = project.basePath ?: return
    val stamp = bin.lastModified()
    if (project.getUserData(generatedWith) == stamp) return
    project.putUserData(generatedWith, stamp)
    val out = try {
        ExecUtil.execAndGetOutput(
            GeneralCommandLine(bin.path, "generate", dir)
                .withParentEnvironmentType(GeneralCommandLine.ParentEnvironmentType.CONSOLE)
        )
    } catch (e: Exception) {
        project.putUserData(generatedWith, null) // probably caught in the middle of an install: try again next time
        return
    }
    val changed = out.stdout.trim()
    if (changed.isNotEmpty()) {
        LocalFileSystem.getInstance().findFileByPath(dir)?.let { VfsUtil.markDirtyAndRefresh(true, true, true, it) }
        notify(project, "Code mit dem neuen fyneform erzeugt:\n$changed", NotificationType.INFORMATION)
    }
    if (out.exitCode != 0) notify(project, "Code nicht erzeugt:\n${out.stderr.trim()}")
}

private val offered = AtomicReference<String>()

/** Has the IDE check for updates now if the local repository has a newer version; on its own it looks once a day. */
private fun checkPlugin() {
    val xml = runCatching { repository.readText() }.getOrNull() ?: return
    val latest = Regex("""version="([\d.]+)"""").find(xml.substringAfter("<plugin "))?.groupValues?.get(1) ?: return
    val installed = PluginManagerCore.getPlugin(PluginId.getId("dev.fyneform.goland"))?.version ?: return
    if (VersionComparatorUtil.compare(latest, installed) <= 0 || offered.getAndSet(latest) == latest) return
    UpdateChecker.updateAndShowResult()
}

internal fun notify(project: Project, text: String, type: NotificationType = NotificationType.WARNING) =
    NotificationGroupManager.getInstance().getNotificationGroup("Fyne Designer")
        .createNotification(text.replace("\n", "<br>"), type).notify(project)
