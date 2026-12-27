package com.ux459.ankoo

import android.os.Handler
import android.os.Looper
import androidx.annotation.NonNull
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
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

    override fun configureFlutterEngine(@NonNull flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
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

        val digest = MessageDigest.getInstance("SHA-256")
        openRuntimeAsset(ROOTFS_ASSET).use { input ->
            FileOutputStream(archive).use { output ->
                val buffer = ByteArray(DEFAULT_BUFFER_SIZE)
                while (true) {
                    val count = input.read(buffer)
                    if (count < 0) break
                    digest.update(buffer, 0, count)
                    output.write(buffer, 0, count)
                }
            }
        }
        val actual = digest.digest().joinToString("") {
            "%02x".format(it.toInt() and 0xff)
        }
        if (actual != expected) {
            archive.delete()
            throw IOException("The embedded Debian image failed its SHA-256 check.")
        }

        if (!staging.parentFile!!.exists() && !staging.parentFile!!.mkdirs()) {
            throw IOException("Could not create the runtime directory.")
        }
        if (staging.exists() && !staging.deleteRecursively()) {
            throw IOException("Could not remove an incomplete rootfs extraction.")
        }
        if (!staging.mkdirs()) {
            throw IOException("Could not create a temporary rootfs directory.")
        }

        val extraction = ProcessBuilder(
            "/system/bin/toybox",
            "tar",
            "-xf",
            archive.absolutePath,
            "-C",
            staging.absolutePath,
        ).redirectErrorStream(true).start()
        val output = extraction.inputStream.bufferedReader().use { it.readText() }
        val exitCode = extraction.waitFor()
        archive.delete()
        if (exitCode != 0) {
            staging.deleteRecursively()
            throw IOException("Debian image extraction failed: ${output.take(1200)}")
        }
        if (!File(staging, "etc/ankoo-release").isFile) {
            staging.deleteRecursively()
            throw IOException("The extracted image is missing its AnKoo release marker.")
        }

        if (target.exists() && !target.deleteRecursively()) {
            staging.deleteRecursively()
            throw IOException("Could not replace the incomplete rootfs.")
        }
        if (!staging.renameTo(target)) {
            staging.deleteRecursively()
            throw IOException("Could not atomically install the Debian image.")
        }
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

    override fun onDestroy() {
        worker.shutdown()
        super.onDestroy()
    }

    companion object {
        private const val CHANNEL = "com.ux459.ankoo/runtime"
        private const val ROOTFS_VERSION = "ankoo-debian-trixie-arm64-v1"
        private const val ROOTFS_ASSET = "runtime/rootfs-arm64.tar"
        private const val ROOTFS_CHECKSUM_ASSET = "runtime/rootfs-arm64.sha256"
    }
}
