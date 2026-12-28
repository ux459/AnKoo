import gzip
import hashlib
from io import BytesIO
from pathlib import Path
import tarfile
import tempfile
import unittest

from tooling.prepare_android import configure_gradle_text, prepare_rootfs_asset


GRADLE_TEMPLATE = """\
plugins {
    id("com.android.application")
    id("dev.flutter.flutter-gradle-plugin")
}

android {
    namespace = "com.ux459.ankoo"
    compileSdk = flutter.compileSdkVersion
    ndkVersion = flutter.ndkVersion

    defaultConfig {
        applicationId = "com.ux459.ankoo"
        minSdk = flutter.minSdkVersion
        targetSdk = flutter.targetSdkVersion
        versionCode = flutter.versionCode
        versionName = flutter.versionName
    }

    buildTypes {
        release {
            signingConfig = signingConfigs.getByName("debug")
        }
    }
}
"""


class PrepareRootfsAssetTests(unittest.TestCase):
    def test_unpacks_and_checksums_rootfs_tar(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            tar_bytes = BytesIO()
            content = b"AnKoo test rootfs\n"
            with tarfile.open(fileobj=tar_bytes, mode="w:") as archive:
                info = tarfile.TarInfo("etc/ankoo-release")
                info.size = len(content)
                archive.addfile(info, BytesIO(content))

            source = root / "rootfs.tar.gz"
            source.write_bytes(gzip.compress(tar_bytes.getvalue()))
            source_checksum = root / "source.sha256"
            source_checksum.write_text(
                f"{hashlib.sha256(source.read_bytes()).hexdigest()}  rootfs.tar.gz\n",
                encoding="ascii",
            )
            target = root / "android" / "rootfs.tar"
            target_checksum = root / "android" / "rootfs.sha256"

            prepare_rootfs_asset(source, source_checksum, target, target_checksum)

            self.assertEqual(target.read_bytes(), tar_bytes.getvalue())
            self.assertTrue(
                target_checksum.read_text(encoding="ascii").startswith(
                    f"{hashlib.sha256(target.read_bytes()).hexdigest()}  "
                )
            )

    def test_rejects_compressed_rootfs_with_wrong_checksum(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source = root / "rootfs.tar.gz"
            source.write_bytes(gzip.compress(b"rootfs"))
            source_checksum = root / "source.sha256"
            source_checksum.write_text(f"{'0' * 64}  rootfs.tar.gz\n", encoding="ascii")

            with self.assertRaisesRegex(ValueError, "checksum mismatch"):
                prepare_rootfs_asset(
                    source,
                    source_checksum,
                    root / "android" / "rootfs.tar",
                    root / "android" / "rootfs.sha256",
                )


class ConfigureGradleTests(unittest.TestCase):
    def test_applies_min_sdk_packaging_and_preview_signing(self):
        configured = configure_gradle_text(GRADLE_TEMPLATE)

        self.assertIn("minSdk = 31", configured)
        self.assertNotIn("minSdk = flutter.minSdkVersion", configured)
        self.assertIn("useLegacyPackaging = true", configured)
        self.assertIn('create("ankooPreview")', configured)
        self.assertIn('signingConfigs {\n        create("ankooPreview") {\n', configured)
        self.assertIn('storeFile = file("ankoo-preview.p12")', configured)
        self.assertIn('signingConfig = signingConfigs.getByName("ankooPreview")', configured)
        self.assertNotIn('signingConfig = signingConfigs.getByName("debug")', configured)
        self.assertIn("debug {", configured)

    def test_is_idempotent(self):
        configured = configure_gradle_text(GRADLE_TEMPLATE)

        self.assertEqual(configure_gradle_text(configured), configured)

    def test_rejects_scaffolding_without_min_sdk(self):
        with self.assertRaisesRegex(RuntimeError, "minimum SDK"):
            configure_gradle_text("android {\n    buildTypes {\n    }\n}\n")


if __name__ == "__main__":
    unittest.main()
