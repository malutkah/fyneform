package fyneform

import com.intellij.execution.configurations.PathEnvironmentVariableUtil
import com.intellij.openapi.application.PathManager
import com.intellij.openapi.components.PersistentStateComponent
import com.intellij.openapi.components.Service
import com.intellij.openapi.components.State
import com.intellij.openapi.components.Storage
import com.intellij.openapi.components.service
import com.intellij.openapi.options.Configurable
import com.intellij.openapi.util.SystemInfo
import com.intellij.util.EnvironmentUtil
import com.intellij.util.system.CpuArch
import java.awt.BorderLayout
import java.io.File
import javax.swing.BoxLayout
import javax.swing.JComponent
import javax.swing.JLabel
import javax.swing.JPanel
import javax.swing.JTextField

@Service(Service.Level.APP)
@State(name = "FyneformSettings", storages = [Storage("fyneform.xml")])
class FyneSettings : PersistentStateComponent<FyneSettings.Data> {
    class Data {
        var binary: String = ""
    }

    private var data = Data()
    override fun getState() = data
    override fun loadState(state: Data) {
        data = state
    }

    companion object {
        fun get(): FyneSettings = service()

        /** The fyneform command: the setting, else PATH, else $GOPATH/bin where `go install` puts it, else the plugin's own. */
        fun binary(): File? {
            val set = get().state.binary.trim()
            if (set.isNotEmpty()) return File(set).takeIf { it.canExecute() }
            val name = if (SystemInfo.isWindows) "fyneform.exe" else "fyneform"
            PathEnvironmentVariableUtil.findInPath(name)?.let { return it }
            val gopath = EnvironmentUtil.getValue("GOPATH")?.split(File.pathSeparator)?.firstOrNull()
                ?: (System.getProperty("user.home") + "/go")
            return File(gopath, "bin/$name").takeIf { it.canExecute() } ?: bundled()
        }

        /** The program shipped in the plugin's bin folder (see build.gradle.kts), if there is one for this computer. */
        private fun bundled(): File? {
            val os = when {
                SystemInfo.isWindows -> "windows"
                SystemInfo.isMac -> "darwin"
                else -> "linux"
            }
            val arch = if (CpuArch.isArm64()) "arm64" else "amd64"
            val plugin = PathManager.getJarPathForClass(FyneSettings::class.java)?.let { File(it).parentFile?.parentFile }
            val f = File(plugin ?: return null, "bin/fyneform-$os-$arch" + if (SystemInfo.isWindows) ".exe" else "")
            return f.takeIf { it.isFile && (it.canExecute() || it.setExecutable(true)) } // unpacking can drop the x bit
        }
    }
}

class SettingsConfigurable : Configurable {
    private val field = JTextField()

    override fun getDisplayName() = "Fyne Designer"

    override fun createComponent(): JComponent {
        val row = JPanel(BorderLayout(8, 0))
        row.add(JLabel("fyneform-Programm:"), BorderLayout.WEST)
        row.add(field, BorderLayout.CENTER)
        val found = FyneSettings.binary()?.path ?: "nicht gefunden"
        val hint = JLabel("<html>Leer lassen, um es automatisch zu suchen (PATH, dann ~/go/bin, sonst das mitgelieferte). Gefunden: $found</html>")
        val panel = JPanel()
        panel.layout = BoxLayout(panel, BoxLayout.Y_AXIS)
        panel.add(row)
        panel.add(hint)
        val outer = JPanel(BorderLayout())
        outer.add(panel, BorderLayout.NORTH)
        return outer
    }

    override fun isModified() = field.text.trim() != FyneSettings.get().state.binary
    override fun apply() {
        FyneSettings.get().state.binary = field.text.trim()
    }

    override fun reset() {
        field.text = FyneSettings.get().state.binary
    }
}
