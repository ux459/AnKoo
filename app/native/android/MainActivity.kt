package com.ux459.ankoo

import android.os.Handler
import android.os.Looper
import androidx.annotation.NonNull
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.EventChannel
import io.flutter.plugin.common.MethodChannel
import java.io.File
import java.io.FileNotFoundException
import java.io.FileOutputStream
import java.io.IOException
import java.security.MessageDigest
import java.util.concurrent.Executors

class MainActivity : FlutterActivity() {
    private val worker = Executors.newSingleThreadExecutor()
    private val mainHandler = Handler(Looper.getMainLooper())
    private var progressSink: EventChannel.EventSink? = null

    override fun configureFlutterEngine(@NonNull flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        EventChannel(flutterEngine.dartExecutor.binaryMessenger, PROGRESS_CHANNEL)
            .setStreamHandler(
                object : EventChannel.StreamHandler {
                    override fun onListen(arguments: Any?, events: EventChannel.EventSink?) {
                        progressSink = events
                    }

                    override fun onCancel(arguments: Any?) {
                        progressSink = null
                    }
                },
            )
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, SESSION_CHANNEL)
            .setMethodCallHandler { call, result ->
                when (call.method) {
                    "start" -> {
                        AnkooService.start(applicationContext)
                        result.success(true)
                    }
                    "stop" -> {
                        AnkooService.stop(applicationContext)
                        result.success(true)
                    }
                    else -> result.notImplemented()
                }
            }
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, CHANNEL)
            .setMethodCallHandler { call, result ->
                when (call.method) {
                    "prepareRuntime" -> worker.execute {
                        try {
                            val runtime = prepareRuntime()
                            mainHandler.post { result.success(runtime) }
                        } catch (error: Exception) {
                            mainHandler.post {
                                result.error(
                                    "RUNTIME_PREPARATION_FAILED",
                                    error.message ?: error.javaClass.simpleName,
                                    null,
                                )
                            }
                        }
                    }
                    else -> result.notImplemented()
                }
            }
    }

    private fun prepareRuntime(): Map<String, String> {
        val runtimeHome = File(filesDir, "ankoo")
        val rootfs = File(runtimeHome, "runtime/$ROOTFS_VERSION/rootfs")
        val marker = File(rootfs, "etc/ankoo-release")
        if (!marker.isFile) {
            installRootfs(rootfs)
        }

        reportProgress(STAGE_PREPARING)
        val nativeLibraries = File(applicationInfo.nativeLibraryDir)
        val proot = File(nativeLibraries, "libproot.so")
        val loader = File(nativeLibraries, "libproot-loader.so")
        if (!proot.canExecute() || !loader.isFile) {
            throw IOException("The arm64 PRoot runtime is missing from the APK.")
        }

        val home = File(runtimeHome, "home")
        val temporary = File(cacheDir, "proot")
        val linkBacking = File(runtimeHome, "proot-l2s")
        listOf(home, temporary, linkBacking).forEach {
            if (!it.exists() && !it.mkdirs()) {
                throw IOException("Could not create runtime directory: ${it.path}")
            }
        }

        return mapOf(
            "proot" to proot.absolutePath,
            "loader" to loader.absolutePath,
            "nativeLibraries" to nativeLibraries.absolutePath,
            "rootfs" to rootfs.absolutePath,
            "home" to home.absolutePath,
            "temporary" to temporary.absolutePath,
            "linkBacking" to linkBacking.absolutePath,
        )
    }

    private fun installRootfs(target: File) {
        val archive = File(cacheDir, "ankoo-rootfs.tar")
        val staging = File(target.parentFile, ".rootfs-staging")
        val expected = openRuntimeAsset(ROOTFS_CHECKSUM_ASSET).bufferedReader().use {
            it.readLine()?.trim()?.substringBefore(' ')
        } ?: throw IOException("The rootfs checksum asset is empty.")
        if (!expected.matches(Regex("[0-9a-f]{64}"))) {
            throw IOException("The rootfs checksum asset is invalid.")
        }

        try {
            copyAndVerifyArchive(archive, expected)
            extractArchive(archive, staging)
            validateRootfs(staging)
            installStaging(staging, target)
        } finally {
            archive.delete()
            if (staging.exists()) {
                staging.deleteRecursively()
            }
        }
        reportProgress(STAGE_READY)
    }

    private fun copyAndVerifyArchive(archive: File, expected: String) {
        val total = assetSize(ROOTFS_ASSET)
        val digest = MessageDigest.getInstance("SHA-256")
        var copied = 0L
        reportProgress(STAGE_VERIFYING, 0, total)
        openRuntimeAsset(ROOTFS_ASSET).use { input ->
            FileOutputStream(archive).use { output ->
                val buffer = ByteArray(COPY_BUFFER_SIZE)
                while (true) {
                    val count = input.read(buffer)
                    if (count < 0) break
                    digest.update(buffer, 0, count)
                    output.write(buffer, 0, count)
                    copied += count
                    if (copied % PROGRESS_INTERVAL < COPY_BUFFER_SIZE) {
                        reportProgress(STAGE_VERIFYING, copied, total)
                    }
                }
            }
        }
        val actual = digest.digest().joinToString("") { "%02x".format(it.toInt() and 0xff) }
        if (actual != expected) {
            throw IOException("The embedded Debian image failed its SHA-256 check.")
        }
        reportProgress(STAGE_VERIFYING, copied, total)
    }

    private fun extractArchive(archive: File, staging: File) {
        reportProgress(STAGE_EXTRACTING, 0, null)
        if (staging.exists() && !staging.deleteRecursively()) {
            throw IOException("Could not remove an incomplete Debian extraction.")
        }
        if (!staging.mkdirs()) {
            throw IOException("Could not create a temporary Debian directory.")
        }

        val extraction = ProcessBuilder(
            "/system/bin/toybox",
            "tar",
            "-x",
            "-v",
            "-f",
            archive.absolutePath,
            "-C",
            staging.absolutePath,
        ).redirectErrorStream(true).start()

        var entries = 0L
        val diagnostics = ArrayDeque<String>()
        val reader = extraction.inputStream.bufferedReader()
        var line = reader.readLine()
        while (line != null) {
            val entry = line.trim()
            if (entry.isNotEmpty()) {
                entries++
                if (diagnostics.size == MAX_DIAGNOSTIC_LINES) {
                    diagnostics.removeFirst()
                }
                diagnostics.addLast(entry)
                if (entries % 100L == 0L) {
                    reportProgress(STAGE_EXTRACTING, entries, null, entry.take(120))
                }
            }
            line = reader.readLine()
        }
        reader.close()
        val exitCode = extraction.waitFor()
        if (exitCode != 0) {
            throw IOException(
                "Debian image extraction failed (tar exited with $exitCode): " +
                    diagnostics.joinToString(" | ").take(MAX_ERROR_LENGTH),
            )
        }
        if (entries < MINIMUM_ROOTFS_ENTRIES) {
            throw IOException("The extracted Debian image is incomplete ($entries entries).")
        }
        reportProgress(STAGE_EXTRACTING, entries, null)
    }

    private fun validateRootfs(root: File) {
        reportProgress(STAGE_VALIDATING)
        val missing = REQUIRED_ROOTFS_ENTRIES.filterNot { File(root, it).exists() }
        if (missing.isNotEmpty()) {
            throw IOException("The extracted Debian image is missing: ${missing.joinToString()}")
        }
    }

    private fun installStaging(staging: File, target: File) {
        if (target.exists() && !target.deleteRecursively()) {
            throw IOException("Could not replace the incomplete Debian image.")
        }
        if (!staging.renameTo(target)) {
            throw IOException("Could not atomically install the Debian image.")
        }
    }

    private fun assetSize(name: String): Long? = try {
        val descriptor = assets.openFd(name)
        try {
            descriptor.length
        } finally {
            descriptor.close()
        }
    } catch (error: IOException) {
        null
    }

    private fun openRuntimeAsset(name: String) = try {
        assets.open(name)
    } catch (error: FileNotFoundException) {
        val available = assets.list("runtime")?.joinToString().orEmpty()
        throw IOException(
            "Required runtime asset '$name' is missing from the APK. " +
                "Available runtime assets: ${available.ifEmpty { "(none)" }}.",
            error,
        )
    }

    private fun reportProgress(
        stage: String,
        completed: Long? = null,
        total: Long? = null,
        detail: String? = null,
    ) {
        val payload = mapOf(
            "stage" to stage,
            "completed" to completed,
            "total" to total,
            "detail" to detail,
        )
        mainHandler.post { progressSink?.success(payload) }
    }

    override fun onDestroy() {
        worker.shutdown()
        super.onDestroy()
    }

    companion object {
        private const val CHANNEL = "com.ux459.ankoo/runtime"
        private const val PROGRESS_CHANNEL = "com.ux459.ankoo/runtime_progress"
        private const val SESSION_CHANNEL = "com.ux459.ankoo/session"
        private const val ROOTFS_VERSION = "ankoo-debian-trixie-arm64-v5"
        private const val ROOTFS_ASSET = "runtime/rootfs-arm64.tar"
        private const val ROOTFS_CHECKSUM_ASSET = "runtime/rootfs-arm64.sha256"

        private const val STAGE_VERIFYING = "verifying"
        private const val STAGE_EXTRACTING = "extracting"
        private const val STAGE_VALIDATING = "validating"
        private const val STAGE_PREPARING = "preparing"
        private const val STAGE_READY = "ready"

        private const val COPY_BUFFER_SIZE = 256 * 1024
        private const val PROGRESS_INTERVAL = 4L * 1024 * 1024
        private const val MAX_DIAGNOSTIC_LINES = 6
        private const val MAX_ERROR_LENGTH = 800
        private const val MINIMUM_ROOTFS_ENTRIES = 500

        private val REQUIRED_ROOTFS_ENTRIES = listOf(
            "etc/ankoo-release",
            "etc/passwd",
            "etc/group",
            "bin/bash",
            "usr/bin/env",
            "usr/bin/apt",
            "usr/bin/dpkg",
            "var/lib/dpkg/status",
        )
    }
}
