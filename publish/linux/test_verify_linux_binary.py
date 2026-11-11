import copy
import unittest

from verify_linux_binary import WAILS_MODULE, validate_build_info


class LinuxBinaryValidationTests(unittest.TestCase):
    def setUp(self):
        self.module = {"Path": WAILS_MODULE, "Version": "v3.1.0"}
        self.info = {
            "GoVersion": "go1.26.10",
            "Path": "trace-browser",
            "Deps": [dict(self.module)],
            "Settings": [
                {"Key": "GOOS", "Value": "linux"},
                {"Key": "GOARCH", "Value": "amd64"},
                {"Key": "CGO_ENABLED", "Value": "1"},
            ],
        }

    def test_accepts_matching_native_linux_binary(self):
        self.assertEqual(validate_build_info(self.info, self.module, "amd64")["wailsVersion"], "v3.1.0")

    def test_rejects_stale_or_unverifiable_dependencies(self):
        for dependencies in (
            [{"Path": WAILS_MODULE, "Version": "v3.0.0-alpha.96"}],
            [{**self.module, "Replace": {"Path": "./local-wails"}}],
            [],
        ):
            with self.subTest(dependencies=dependencies), self.assertRaises(ValueError):
                info = {**self.info, "Deps": dependencies}
                validate_build_info(info, self.module, "amd64")

    def test_rejects_wrong_platform_architecture_or_cgo(self):
        for key, wrong_value in (("GOOS", "windows"), ("GOARCH", "arm64"), ("CGO_ENABLED", "0")):
            with self.subTest(key=key), self.assertRaises(ValueError):
                info = copy.deepcopy(self.info)
                next(item for item in info["Settings"] if item["Key"] == key)["Value"] = wrong_value
                validate_build_info(info, self.module, "amd64")

    def test_rejects_other_go_executables(self):
        with self.assertRaises(ValueError):
            validate_build_info({**self.info, "Path": WAILS_MODULE + "/cmd/wails3"}, self.module, "amd64")

    def test_rejects_missing_build_settings_and_local_modules(self):
        with self.assertRaises(ValueError):
            validate_build_info({**self.info, "Settings": []}, self.module, "amd64")
        with self.assertRaises(ValueError):
            validate_build_info(self.info, {**self.module, "Replace": {"Path": "./local-wails"}}, "amd64")


if __name__ == "__main__":
    unittest.main()
