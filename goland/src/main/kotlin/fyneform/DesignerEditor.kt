package fyneform

import com.google.gson.JsonParser
import com.intellij.execution.configurations.GeneralCommandLine
import com.intellij.execution.process.KillableColoredProcessHandler
import com.intellij.execution.RunContentExecutor
import com.intellij.icons.AllIcons
import com.intellij.openapi.actionSystem.ActionManager
import com.intellij.openapi.actionSystem.ActionUpdateThread
import com.intellij.openapi.actionSystem.AnAction
import com.intellij.openapi.actionSystem.AnActionEvent
import com.intellij.openapi.actionSystem.DefaultActionGroup
import com.intellij.openapi.application.ApplicationManager
import com.intellij.openapi.diagnostic.logger
import com.intellij.openapi.fileEditor.FileDocumentManager
import com.intellij.openapi.fileEditor.FileDocumentManagerListener
import com.intellij.openapi.fileEditor.FileEditor
import com.intellij.openapi.fileEditor.FileEditorLocation
import com.intellij.openapi.fileEditor.FileEditorPolicy
import com.intellij.openapi.fileEditor.FileEditorProvider
import com.intellij.openapi.fileEditor.FileEditorState
import com.intellij.openapi.fileEditor.OpenFileDescriptor
import com.intellij.openapi.options.ShowSettingsUtil
import com.intellij.openapi.project.DumbAware
import com.intellij.openapi.project.Project
import com.intellij.openapi.ui.Messages
import com.intellij.openapi.util.UserDataHolderBase
import com.intellij.openapi.vfs.LocalFileSystem
import com.intellij.openapi.vfs.VfsUtil
import com.intellij.openapi.vfs.VirtualFile
import com.intellij.ui.components.JBLabel
import com.intellij.ui.jcef.JBCefApp
import com.intellij.ui.jcef.JBCefBrowser
import com.intellij.ui.jcef.JBCefBrowserBase
import com.intellij.ui.jcef.JBCefJSQuery
import org.cef.browser.CefBrowser
import org.cef.browser.CefFrame
import org.cef.handler.CefLoadHandlerAdapter
import java.awt.BorderLayout
import java.beans.PropertyChangeListener
import java.beans.PropertyChangeSupport
import java.io.File
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import javax.swing.JButton
import javax.swing.JComponent
import javax.swing.JPanel
import javax.swing.SwingConstants

class DesignerEditorProvider : FileEditorProvider, DumbAware {
    override fun accept(project: Project, file: VirtualFile) = file.name.endsWith(".form.json")
    override fun createEditor(project: Project, file: VirtualFile): FileEditor = DesignerEditor(project, file)
    override fun getEditorTypeId() = "fyneform-designer"
    override fun getPolicy() = FileEditorPolicy.PLACE_BEFORE_DEFAULT_EDITOR // the JSON stays one tab away
}

/**
 * Hosts the page of `fyneform design` in JCEF. The page does all the designing and saving;
 * this class starts the server, saves with the IDE, and turns the page's messages into IDE actions.
 */
class DesignerEditor(private val project: Project, private val file: VirtualFile) : UserDataHolderBase(), FileEditor {
    private val root = JPanel(BorderLayout())
    private val content = JPanel(BorderLayout())
    private val changes = PropertyChangeSupport(this)
    private var browser: JBCefBrowser? = null
    private var process: Process? = null
    private var startedWith = 0L // modification time of the fyneform program behind this designer
    @Volatile private var dirty = false
    @Volatile private var disposed = false
    @Volatile private var saved: CountDownLatch? = null

    init {
        val toolbar = ActionManager.getInstance().createActionToolbar(
            "FyneDesigner", DefaultActionGroup(RunAction(), OpenCodeAction()), true
        )
        toolbar.targetComponent = root
        root.add(toolbar.component, BorderLayout.NORTH)
        root.add(content, BorderLayout.CENTER)
        show(JBLabel("Designer startet …", SwingConstants.CENTER))
        ApplicationManager.getApplication().messageBus.connect(this)
            .subscribe(FileDocumentManagerListener.TOPIC, object : FileDocumentManagerListener {
                // ⌘S and the IDE's autosave also save the designer.
                // Later, because the server edits the handler file and must see what the IDE is writing now.
                override fun beforeAllDocumentsSaving() {
                    if (dirty) ApplicationManager.getApplication().invokeLater { js("save()") }
                }
            })
        start()
    }

    private fun start() {
        if (!JBCefApp.isSupported()) return fail("Der eingebaute Browser (JCEF) ist in dieser IDE nicht verfügbar.")
        val bin = FyneSettings.binary()
            ?: return fail("Das Programm fyneform wurde nicht gefunden. Für diesen Computer liegt keins im Plugin, oder der Pfad in den Einstellungen stimmt nicht.")
        startedWith = bin.lastModified()
        ApplicationManager.getApplication().executeOnPooledThread {
            try {
                val p = GeneralCommandLine(bin.path, "design", "-open=false", file.path)
                    .withParentEnvironmentType(GeneralCommandLine.ParentEnvironmentType.CONSOLE)
                    .withWorkDirectory(file.parent.path)
                    .withRedirectErrorStream(true)
                    .createProcess()
                process = p
                val out = p.inputStream.bufferedReader()
                val early = StringBuilder()
                var url: String? = null
                while (url == null) {
                    val line = out.readLine() ?: break
                    if (line.startsWith("http://")) url = line else early.appendLine(line)
                }
                if (url == null) {
                    ApplicationManager.getApplication().invokeLater { fail("fyneform design ist beendet:\n$early") }
                    return@executeOnPooledThread
                }
                // Keep reading, or Fyne's log lines fill the pipe and the server blocks.
                Thread { out.forEachLine { LOG.debug(it) } }.apply { isDaemon = true }.start()
                ApplicationManager.getApplication().invokeLater { if (!disposed) open(url) }
            } catch (e: Exception) {
                ApplicationManager.getApplication().invokeLater { fail("fyneform design ließ sich nicht starten: ${e.message}") }
            }
        }
    }

    /** Loads the designer of a newly installed fyneform; unsaved work waits for the next time. */
    fun restartIfOutdated(bin: File) {
        val old = browser ?: return
        if (dirty || disposed || bin.lastModified() == startedWith) return
        browser = null
        process?.destroy()
        show(JBLabel("Designer wird aktualisiert …", SwingConstants.CENTER))
        old.dispose()
        start()
    }

    private fun open(url: String) {
        val b = JBCefBrowser.createBuilder().build()
        // The query must exist before the native browser is created, i.e. before the component is shown.
        val query = JBCefJSQuery.create(b as JBCefBrowserBase)
        query.addHandler { msg -> onMessage(msg); null }
        b.jbCefClient.addLoadHandler(object : CefLoadHandlerAdapter() {
            override fun onLoadEnd(cb: CefBrowser, frame: CefFrame, httpStatusCode: Int) {
                if (frame.isMain) cb.executeJavaScript(
                    "window.fyneformHost = function (m) { ${query.inject("JSON.stringify(m)")} };", cb.url, 0
                )
            }
        }, b.cefBrowser)
        browser = b
        show(b.component)
        b.loadURL(url)
    }

    private fun onMessage(json: String) {
        val m = runCatching { JsonParser.parseString(json).asJsonObject }.getOrNull() ?: return
        when (m["type"]?.asString) {
            "dirty" -> {
                val now = m["value"].asBoolean
                if (now != dirty) {
                    dirty = now
                    ApplicationManager.getApplication().invokeLater {
                        changes.firePropertyChange(FileEditor.getPropModified(), !now, now)
                    }
                }
            }
            "saved" -> {
                VfsUtil.markDirtyAndRefresh(true, false, true, file.parent)
                saved?.countDown()
            }
            "open" -> ApplicationManager.getApplication().executeOnPooledThread {
                val target = LocalFileSystem.getInstance().refreshAndFindFileByPath(m["file"].asString)
                    ?: return@executeOnPooledThread
                ApplicationManager.getApplication().invokeLater {
                    OpenFileDescriptor(project, target, m["line"].asInt - 1, 0).navigate(true)
                }
            }
        }
    }

    private fun js(code: String) {
        val cb = browser?.cefBrowser ?: return
        cb.executeJavaScript(code, cb.url, 0)
    }

    /** Saves if there are changes and waits for it; call off the UI thread, except on dispose. */
    private fun saveAndWait(seconds: Long) {
        if (!dirty || browser == null) return
        val latch = CountDownLatch(1)
        saved = latch
        js("save()")
        latch.await(seconds, TimeUnit.SECONDS)
    }

    private fun show(c: JComponent) {
        content.removeAll()
        content.add(c, BorderLayout.CENTER)
        content.revalidate()
        content.repaint()
    }

    private fun fail(text: String) {
        val p = JPanel(BorderLayout())
        p.add(JBLabel("<html><div style='padding:16px'>${text.replace("\n", "<br>")}</div></html>"), BorderLayout.NORTH)
        val settings = JButton("Einstellungen öffnen")
        settings.addActionListener { ShowSettingsUtil.getInstance().showSettingsDialog(project, SettingsConfigurable::class.java) }
        p.add(JPanel().apply { add(settings) }, BorderLayout.CENTER)
        show(p)
    }

    override fun selectNotify() {
        // selectNotify is not write-safe; saving documents must wait for invokeLater.
        ApplicationManager.getApplication().invokeLater {
            // Code edited in other tabs goes to disk first, so new handler stubs are appended to the latest text.
            FileDocumentManager.getInstance().saveAllDocuments()
            // Pick up edits made in the JSON tab, unless the designer has unsaved work of its own.
            if (!dirty) js("window.syncWithDisk ? syncWithDisk() : location.reload()")
        }
    }

    private inner class RunAction : AnAction("Ausführen", "Speichert und startet die App mit go run", AllIcons.Actions.Execute), DumbAware {
        override fun getActionUpdateThread() = ActionUpdateThread.BGT
        override fun actionPerformed(e: AnActionEvent) {
            val dir = file.parent.path
            ApplicationManager.getApplication().executeOnPooledThread {
                saveAndWait(10)
                ApplicationManager.getApplication().invokeLater {
                    try {
                        val cmd = GeneralCommandLine("go", "run", ".")
                            .withWorkDirectory(dir)
                            .withParentEnvironmentType(GeneralCommandLine.ParentEnvironmentType.CONSOLE)
                        RunContentExecutor(project, KillableColoredProcessHandler(cmd))
                            .withTitle("Fyne: ${file.parent.name}")
                            .withActivateToolWindow(true)
                            .run()
                    } catch (ex: Exception) {
                        Messages.showErrorDialog(project, "go run ließ sich nicht starten: ${ex.message}", "Fyne Designer")
                    }
                }
            }
        }
    }

    private inner class OpenCodeAction : AnAction("Code öffnen", "Öffnet die Datei mit den Event-Handlern", AllIcons.FileTypes.Text), DumbAware {
        override fun getActionUpdateThread() = ActionUpdateThread.BGT
        override fun actionPerformed(e: AnActionEvent) {
            val form = JsonParser.parseString(VfsUtil.loadText(file)).asJsonObject.get("name").asString
            val code = file.parent.findChild(form.lowercase() + ".go") ?: return // named after the form, not after its file
            OpenFileDescriptor(project, code).navigate(true)
        }
    }

    override fun getComponent(): JComponent = root
    override fun getPreferredFocusedComponent(): JComponent? = browser?.component
    override fun getName() = "Designer"
    override fun getFile() = file
    override fun setState(state: FileEditorState) {}
    override fun isModified() = dirty
    override fun isValid() = file.isValid
    override fun getCurrentLocation(): FileEditorLocation? = null
    override fun addPropertyChangeListener(listener: PropertyChangeListener) = changes.addPropertyChangeListener(listener)
    override fun removePropertyChangeListener(listener: PropertyChangeListener) = changes.removePropertyChangeListener(listener)

    override fun dispose() {
        disposed = true
        // The page saves through the server, so save before either goes away (at most 3 s).
        saveAndWait(3)
        browser?.dispose()
        process?.destroy()
    }

    companion object {
        private val LOG = logger<DesignerEditor>()
    }
}
