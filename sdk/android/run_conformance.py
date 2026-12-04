"""Build the Android AAR and qualify an independent consumer on an owned emulator."""

from __future__ import annotations

import json
import os
from pathlib import Path
import platform
import re
import shutil
import socket
import subprocess
import tempfile
import time
from uuid import uuid4


ROOT = Path(__file__).resolve().parent
REPOSITORY = ROOT.parents[1]


def run(arguments: list[str], *, cwd: Path, environment: dict[str, str], log: Path) -> str:
    with log.open("w") as stream:
        result = subprocess.run(arguments, cwd=cwd, env=environment, stdout=stream, stderr=subprocess.STDOUT)
    output = log.read_text()
    if result.returncode:
        raise RuntimeError(f"Command failed with exit {result.returncode}. Log {log}\n{output[-16000:]}")
    return output


def main() -> None:
    environment = dict(os.environ)
    sdk = Path(environment.get("ANDROID_HOME", Path.home() / "Library/Android/sdk"))
    environment["ANDROID_HOME"] = str(sdk)
    if "JAVA_HOME" not in environment and platform.system() == "Darwin":
        environment["JAVA_HOME"] = subprocess.check_output(["/usr/libexec/java_home", "-v", "17"], text=True).strip()
    build = ROOT / "build"
    build.mkdir(exist_ok=True)
    gradle = ["bash", str(ROOT / "gradlew"), "--console", "plain", "--no-daemon"]
    run(
        gradle + [":library:testDebugUnitTest", ":library:publishReleasePublicationToConformanceRepository"],
        cwd=ROOT, environment=environment, log=build / "library-conformance.log",
    )
    work = Path(tempfile.mkdtemp(prefix="sdk-consumer-", dir=build))
    consumer = work / "consumer"
    shutil.copytree(ROOT / "consumer", consumer, ignore=shutil.ignore_patterns(".gradle", "build"))
    avd_name = "LLMProxySDK-" + uuid4().hex[:12]
    adb = str(sdk / "platform-tools/adb")
    avdmanager = str(sdk / "cmdline-tools/latest/bin/avdmanager")
    emulator_path = str(sdk / "emulator/emulator")
    architecture = "arm64-v8a" if platform.machine() in {"arm64", "aarch64"} else "x86_64"
    image = environment.get("LLM_PROXY_ANDROID_SYSTEM_IMAGE", f"system-images;android-36;google_apis;{architecture}")
    created = False
    emulator = None
    server = None
    serial = ""
    try:
        shutil.copytree(ROOT / "library/build/generated/llmProxySdk/consumer/kotlin", consumer / "src/main/kotlin", dirs_exist_ok=True)
        run(
            gradle + ["assembleDebug", "-PsdkRepository=" + str(build / "repository")],
            cwd=consumer, environment=environment, log=build / "consumer-conformance.log",
        )
        environment["ANDROID_AVD_HOME"] = str(work)
        created_result = subprocess.run(
            [avdmanager, "create", "avd", "--name", avd_name, "--path", str(work / "avd"), "--package", image],
            input="no\n", text=True, capture_output=True, env=environment,
        )
        if created_result.returncode:
            raise RuntimeError(created_result.stdout + created_result.stderr)
        created = True
        port = 5580
        for candidate in range(5580, 5682, 2):
            with socket.socket() as probe:
                try:
                    probe.bind(("127.0.0.1", candidate))
                except OSError:
                    continue
                port = candidate
                break
        serial = f"emulator-{port}"
        with (build / "emulator-conformance.log").open("w") as emulator_log:
            emulator = subprocess.Popen(
                [emulator_path, "-avd", avd_name, "-port", str(port), "-no-window", "-no-audio",
                 "-no-snapshot", "-gpu", "swiftshader_indirect", "-memory", "2048"],
                env=environment, stdout=emulator_log, stderr=subprocess.STDOUT,
            )
        deadline = time.monotonic() + 240
        while time.monotonic() < deadline:
            if emulator.poll() is not None:
                raise RuntimeError((build / "emulator-conformance.log").read_text()[-16000:])
            ready = subprocess.run(
                [adb, "-s", serial, "shell", "getprop", "sys.boot_completed"],
                capture_output=True, text=True, env=environment,
            )
            if ready.stdout.strip() == "1":
                break
            time.sleep(1)
        else:
            raise RuntimeError(f"Emulator did not boot. Log {build / 'emulator-conformance.log'}")
        server = subprocess.Popen(
            ["node", str(REPOSITORY / "tests/sdk-conformance/serve.mjs"), "--mode", "application"],
            cwd=REPOSITORY, env=environment, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
        )
        assert server.stdout is not None
        address = server.stdout.readline()
        if not address:
            raise RuntimeError("Conformance server failed to start")
        origin = json.loads(address)["origin"]
        server_port = origin.rsplit(":", 1)[1]
        run([adb, "-s", serial, "reverse", f"tcp:{server_port}", f"tcp:{server_port}"],
            cwd=ROOT, environment=environment, log=build / "adb-reverse.log")
        apk = consumer / "build/outputs/apk/debug/consumer-debug.apk"
        if not apk.is_file():
            apks = list((consumer / "build/outputs/apk/debug").glob("*.apk"))
            apk, = apks
        run([adb, "-s", serial, "install", "-t", str(apk)], cwd=ROOT, environment=environment, log=build / "consumer-install.log")
        output = run(
            [adb, "-s", serial, "shell", "am", "instrument", "-w", "-e", "origin", origin,
             "com.mprlab.llmproxy.consumer/.Conformance"],
            cwd=ROOT, environment=environment, log=build / "instrumentation-conformance.log",
        )
        report = re.search(r"^INSTRUMENTATION_RESULT: sdk_report=(.+)$", output, re.MULTILINE)
        if report is None or "INSTRUMENTATION_CODE: -1" not in output:
            raise RuntimeError(output)
        result = json.loads(report[1])
        result["environment"] = {"platform": "Android emulator", "image": image, "artifact": "com.mprlab:llm-proxy-client:1.0.0"}
        (build / "conformance-report.json").write_text(json.dumps(result, indent=2) + "\n")
        print(json.dumps(result))
    finally:
        if server is not None:
            server.terminate()
            server.communicate(timeout=10)
        if emulator is not None:
            if serial:
                subprocess.run([adb, "-s", serial, "emu", "kill"], capture_output=True, env=environment)
            try:
                emulator.wait(timeout=20)
            except subprocess.TimeoutExpired:
                emulator.terminate()
                emulator.wait(timeout=10)
        if created:
            subprocess.run([avdmanager, "delete", "avd", "--name", avd_name], capture_output=True, env=environment, check=True)
        shutil.rmtree(work)


if __name__ == "__main__":
    main()
