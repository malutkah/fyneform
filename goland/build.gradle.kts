plugins {
    id("org.jetbrains.kotlin.jvm") version "2.5.0"
    id("org.jetbrains.intellij.platform") version "2.20.1"
}

group = "dev.fyneform"
version = "0.4.3"

repositories {
    mavenCentral()
    intellijPlatform { defaultRepositories() }
}

dependencies {
    intellijPlatform {
        // Build against the installed GoLand instead of downloading an SDK: -Pgoland=/path/to/GoLand.app
        local(providers.gradleProperty("goland").orElse("/Applications/GoLand.app"))
        bundledPlugin("com.intellij.modules.jcef") // JCEF is its own bundled plugin since 2026.x
    }
}

kotlin { jvmToolchain(25) } // GoLand 2026.2 runs on Java 25

intellijPlatform {
    pluginConfiguration {
        ideaVersion { sinceBuild = "262" }
    }
    buildSearchableOptions = false
    instrumentCode = false
}

// The designer program for every computer the plugin may run on. macOS needs cgo, so build the plugin on a Mac.
val programs = listOf("darwin-arm64", "darwin-amd64", "windows-amd64", "windows-arm64", "linux-amd64", "linux-arm64").map { target ->
    tasks.register<Exec>("fyneform-$target") {
        val (os, arch) = target.split("-")
        val out = layout.buildDirectory.file("fyneform/fyneform-$target" + if (os == "windows") ".exe" else "")
        inputs.files(fileTree("..") { include("**/*.go", "go.mod", "go.sum", "cmd/fyneform/web/**"); exclude("goland/**", "examples/**") })
        outputs.file(out)
        workingDir("..")
        environment("GOOS" to os, "GOARCH" to arch, "CGO_ENABLED" to if (os == "darwin") "1" else "0")
        commandLine("go", "build", "-trimpath", "-ldflags", "-s -w", "-o", out.get().asFile.path, "./cmd/fyneform")
    }
}
tasks.withType<org.jetbrains.intellij.platform.gradle.tasks.PrepareSandboxTask> { // the zip and runIde each have one
    from(programs) { into(pluginName.map { "$it/bin" }) }
}

// gradle runIde -PopenProject=/path/to/app opens that project in the sandbox IDE.
tasks.runIde {
    providers.gradleProperty("openProject").orNull?.let { args(it) }
}

// Offers this version as an update in GoLand: the plugin registers this folder as a plugin repository.
tasks.register<Sync>("publishLocal") {
    from(tasks.buildPlugin)
    into(File(System.getProperty("user.home"), ".fyneform/goland"))
    val v = version.toString()
    doLast {
        destinationDir.resolve("updatePlugins.xml").writeText(
            """
            <plugins>
              <plugin id="dev.fyneform.goland" url="fyneform-goland-$v.zip" version="$v">
                <idea-version since-build="262"/>
                <name>Fyne Designer</name>
              </plugin>
            </plugins>
            """.trimIndent() + "\n"
        )
    }
}
