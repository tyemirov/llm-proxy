"""Exercise the shared application SDK through its public package interface."""

from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
import subprocess
import shutil
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Iterator, get_type_hints
from contextlib import contextmanager

import pytest

from llm_proxy_client import (
    Client,
    ClientConfig,
    ClientMessage,
    ClientMessagesRequest,
    LLMProxyClientError,
    LLMProxyHTTPError,
    LLMProxyTransportError,
    Operation,
    SDKHTTPError,
    SDKRequest,
    SDKResponse,
    models,
)


@contextmanager
def service(handler: type[BaseHTTPRequestHandler]) -> Iterator[str]:
    server = ThreadingHTTPServer(("127.0.0.1", 0), handler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        yield f"http://127.0.0.1:{server.server_port}"
    finally:
        server.shutdown()
        thread.join()
        server.server_close()


def test_application_sdk_preserves_binary_results_and_operation_authentication() -> None:
    observed: list[tuple[str, str | None]] = []

    class Handler(BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            observed.append((self.path, self.headers.get("Authorization")))
            self.send_response(200)
            self.send_header("Content-Type", "application/octet-stream")
            self.end_headers()
            self.wfile.write(b"\x00\xff\xfe")

        def log_message(self, *_args: object) -> None:
            pass

    with service(Handler) as origin:
        client = Client(ClientConfig(base_url=origin, secret="private-key"))
        result = client.call(Operation.DOWNLOAD_TENANT_ASSET, SDKRequest(path={"asset_id": "asset/one"}))
    assert result.body == b"\x00\xff\xfe"
    assert observed == [("/model/v1/assets/asset%2Fone/content", "Bearer private-key")]


def test_uploads_forward_declarations_and_preserve_the_api_rejection() -> None:
    data = b"\x00\xff\x03"
    error = b'{"error":{"code":"asset_invalid"}}'
    declarations = (
        "audio/x-future", "Audio/X-Future; profile=MixedCase", "invalid",
        "audio/wav, audio/mpeg", ";leading", "application/json",
    )
    observed: list[tuple[str | None, bytes]] = []

    class Handler(BaseHTTPRequestHandler):
        def do_POST(self) -> None:
            assert self.path == "/model/v1/assets"
            assert self.headers.get("Authorization") == "Bearer private-key"
            observed.append((self.headers.get("Content-Type"), self.rfile.read(int(self.headers["Content-Length"]))))
            self.send_response(400)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(error)

    with service(Handler) as origin:
        client = Client(ClientConfig(base_url=origin, secret="private-key"))
        for declaration in declarations:
            with pytest.raises(SDKHTTPError) as failure:
                client.call(Operation.UPLOAD_TENANT_ASSET, SDKRequest(body=data, content_type=f" \t{declaration}\t "))
            assert failure.value.response.status_code == 400
            assert failure.value.proxy_error_code == "asset_invalid"
            assert failure.value.response.body == error
            with pytest.raises(LLMProxyHTTPError) as native:
                client.upload_asset(data, declaration)
            assert native.value.status_code == 400
            assert native.value.proxy_error_code == "asset_invalid"
            assert native.value.body == error.decode()
    assert observed == [(declaration, data) for declaration in declarations for _ in range(2)]


def test_raw_upload_requires_safe_headers_and_preserves_other_operation_constraints() -> None:
    def transport(request: object, *, timeout: float | None = None) -> SDKResponse:
        pytest.fail("invalid input reached transport")

    client = Client(ClientConfig(base_url="https://proxy.invalid", secret="private-key"), sdk_transport=transport)
    for declaration in ("", " \t ", "audio/wav\r\nextra", "audio/wav\x00", "\vaudio/wav", "audio/wav\x7f", "audio/x-future; name=音"):
        with pytest.raises(LLMProxyClientError, match="content_type"):
            client.call(Operation.UPLOAD_TENANT_ASSET, SDKRequest(body=b"bytes", content_type=declaration))
    with pytest.raises(LLMProxyClientError, match="body_required"):
        client.call(Operation.UPLOAD_TENANT_ASSET, SDKRequest(content_type="audio/wav"))
    with pytest.raises(LLMProxyClientError, match="content_type"):
        client.call(Operation.POST_V2_MESSAGES, SDKRequest(body=b"{}", content_type="audio/x-future"))


def test_typed_media_declarations_accept_new_formats() -> None:
    for model in (
        models.AudioMessageAttachment, models.ImageMessageAttachment,
        models.AudioAssetMessageAttachment, models.ImageAssetMessageAttachment, models.TenantAsset,
    ):
        assert get_type_hints(model)["mime_type"] is str
    assert get_type_hints(models.PublicProviderOffering)["image_mime_types"] == list[str]


def test_asset_response_requires_a_nonblank_declaration_and_preserves_its_value() -> None:
    asset_id = "ast_0123456789abcdef0123456789abcdef"

    def transport(request: object, *, timeout: float | None = None) -> SDKResponse:
        body = json.dumps({
            "asset_id": asset_id, "mime_type": declaration, "size_bytes": 6, "state": "available",
            "created_at": "2026-08-11T10:00:00Z", "expires_at": "2026-08-13T10:00:00Z",
        })
        return SDKResponse(200, body.encode(), {"Content-Type": "application/json"})

    client = Client(ClientConfig(base_url="https://proxy.invalid", secret="private-key"), sdk_transport=transport)
    for declaration in ("audio/x-future", "Audio/X-Future; profile=MixedCase", "unrecognized", "audio/x-future; name=音"):
        assert client.get_asset(asset_id).mime_type == declaration
    for declaration in ("", "   ", None):
        with pytest.raises(LLMProxyTransportError, match="sdk_asset_response_invalid"):
            client.get_asset(asset_id)


def test_application_sdk_retains_pending_and_sanitizes_http_errors() -> None:
    requests: list[bytes | None] = []
    outcomes = [
        SDKResponse(202, b'{"state":"queued"}', {"Retry-After": "2"}),
        SDKResponse(429, b'{"error":{"code":"busy"}}', {"Retry-After": "3"}),
    ]

    def transport(request: object, *, timeout: float | None = None) -> SDKResponse:
        requests.append(getattr(request, "data"))
        return outcomes.pop(0)

    client = Client(ClientConfig(base_url="https://proxy.invalid", secret="private-key"), sdk_transport=transport)
    request = SDKRequest.json({"messages": [{"role": "user", "content": "café"}], "web_search": False, "max_tokens": 0})
    pending = client.call(Operation.POST_V2_MESSAGES, request)
    assert pending.pending
    assert pending.retry_after == "2"
    assert pending.json() == {"state": "queued"}
    with pytest.raises(SDKHTTPError) as failure:
        client.call(Operation.POST_V2_MESSAGES, request)
    assert failure.value.response.status_code == 429
    assert failure.value.response.retry_after == "3"
    assert failure.value.proxy_error_code == "busy"
    assert "private-key" not in str(failure.value)
    assert "busy" not in str(failure.value)
    assert json.loads(requests[0] or b"")["max_tokens"] == 0


def test_application_sdk_rejects_auth_overrides_and_missing_parameters() -> None:
    client = Client(ClientConfig(base_url="https://proxy.invalid", secret="private-key"))
    with pytest.raises(ValueError, match="header"):
        client.call(Operation.LIST_CLIENT_MODELS, SDKRequest(headers={"Authorization": "Bearer other"}))
    with pytest.raises(ValueError, match="path"):
        client.call(Operation.GET_TENANT_ASSET, SDKRequest())


@pytest.mark.parametrize("malformed_location", [False, True])
def test_application_sdk_blocks_redirects_before_credentials_leave_origin(malformed_location: bool) -> None:
    reached: list[str] = []

    class Target(BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            reached.append(self.path)
            self.send_response(200)
            self.end_headers()

        def log_message(self, *_args: object) -> None:
            pass

    with service(Target) as target:
        class Redirect(BaseHTTPRequestHandler):
            def do_GET(self) -> None:
                self.send_response(302)
                self.send_header("Location", "http://[invalid" if malformed_location else target)
                self.end_headers()

            def log_message(self, *_args: object) -> None:
                pass

        with service(Redirect) as origin:
            client = Client(ClientConfig(base_url=origin, secret="private-key"))
            with pytest.raises(SDKHTTPError) as failure:
                client.call(Operation.LIST_CLIENT_MODELS, SDKRequest())
            assert failure.value.response.status_code == 302
    assert reached == []


@pytest.mark.parametrize(("method", "status"), [("POST", 302), ("GET", 307)])
@pytest.mark.parametrize("location", ["/complete", "http://[invalid"])
def test_native_transport_preserves_redirect_as_http_error(method: str, status: int, location: str) -> None:
    requests: list[str] = []
    redirect = True
    result = '{"value":"complete"}'

    class Handler(BaseHTTPRequestHandler):
        def respond(self) -> None:
            self.rfile.read(int(self.headers.get("Content-Length", "0")))
            path = self.path.partition("?")[0]
            requests.append(path)
            if redirect and path != "/complete":
                self.send_response(status)
                self.send_header("Location", location)
                self.send_header("Retry-After", "2")
                body = b"redirect response"
            else:
                self.send_response(200)
                self.send_header("X-LLM-Proxy-Structured-Request-State", "succeeded")
                body = result.encode()
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        do_GET = respond
        do_POST = respond

        def log_message(self, *_args: object) -> None:
            pass

    with service(Handler) as origin:
        client = Client(ClientConfig(base_url=origin, secret="fixture-key"))
        request = ClientMessagesRequest(messages=(ClientMessage(role="user", content="fixture"),))

        def invoke() -> str | None:
            if method == "POST":
                return client.post_messages(request)
            return client.get_text_request("fixture-request").output

        with pytest.raises(LLMProxyHTTPError) as failure:
            invoke()
        assert failure.value.status_code == status
        assert failure.value.headers["retry-after"] == "2"
        assert failure.value.body == "redirect response"
        path = "/v2" if method == "POST" else "/v2/requests"
        assert requests == [path]

        redirect = False
        assert invoke() == result
        assert requests == [path, path]


@pytest.fixture(scope="module")
def built_packages(tmp_path_factory: pytest.TempPathFactory) -> tuple[Path, Path]:
    repository = Path(__file__).resolve().parents[2]
    artifacts = tmp_path_factory.mktemp("sdk-artifacts")
    build = subprocess.run(
        ["uv", "build", "--project", str(repository / "python"), "--out-dir", str(artifacts)],
        cwd=artifacts, capture_output=True, text=True,
    )
    assert build.returncode == 0, build.stderr
    wheel, = artifacts.glob("*.whl")
    source, = artifacts.glob("*.tar.gz")
    return wheel, source


def clean_consumer(tmp_path: Path, python_version: str, artifact: Path | None = None) -> tuple[str, dict[str, str]]:
    uv = shutil.which("uv")
    assert uv is not None
    interpreter = tmp_path / "consumer" / "bin" / "python"
    create = subprocess.run(
        [uv, "venv", "--no-project", "--python", python_version, str(interpreter.parents[1])],
        capture_output=True, text=True,
    )
    assert create.returncode == 0, create.stderr
    environment = {key: value for key, value in os.environ.items() if key not in {"PYTHONPATH", "PYTHONHOME"} and not key.startswith("LLM_PROXY_")}
    environment["PATH"] = str(interpreter.parent)
    assert shutil.which("git", path=environment["PATH"]) is None
    assert shutil.which("gh", path=environment["PATH"]) is None
    if artifact is not None:
        install = subprocess.run(
            [uv, "pip", "install", "--offline", "--python", str(interpreter), str(artifact)],
            cwd=tmp_path, env=environment, capture_output=True, text=True,
        )
        assert install.returncode == 0, install.stderr
        probe = subprocess.run(
            [str(interpreter), "-c", "import json, sys, llm_proxy_client; from importlib.metadata import version; "
             "print(json.dumps({'python': sys.version.split()[0], 'package': version('llm-proxy-client'), "
             "'location': llm_proxy_client.__file__}))"],
            cwd=tmp_path, env=environment, capture_output=True, text=True,
        )
        assert probe.returncode == 0, probe.stderr
        installed = json.loads(probe.stdout)
        assert str(interpreter.parents[1]) in installed["location"]
        print(f"consumer artifact={artifact.name} python={installed['python']} package={installed['package']}")
    return str(interpreter), environment


@pytest.mark.parametrize("python_version", ["3.11", "3.12"])
@pytest.mark.parametrize("artifact_index", [0, 1], ids=["wheel", "sdist"])
def test_built_package_runs_shared_conformance_outside_source(
    tmp_path: Path, built_packages: tuple[Path, Path], python_version: str, artifact_index: int,
) -> None:
    repository = Path(__file__).resolve().parents[2]
    interpreter, environment = clean_consumer(tmp_path, python_version, built_packages[artifact_index])
    fixture_server = subprocess.Popen(
        ["node", str(repository / "tests/sdk-conformance/serve.mjs"), "--mode", "tenant"],
        cwd=repository, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
    )
    try:
        assert fixture_server.stdout is not None
        address = fixture_server.stdout.readline()
        assert address, "Conformance listener failed to start"
        origin = json.loads(address)["origin"]
        run = subprocess.run(
            [interpreter, str(repository / "python/tests/run_sdk_conformance.py"), "--origin", origin],
            cwd=tmp_path, env=environment, capture_output=True, text=True,
        )
        assert run.returncode == 0, run.stdout + run.stderr
        report = json.loads(run.stdout.strip())
        assert report["mode"] == "tenant"
        fixture_root = repository / "tests/sdk-conformance"
        fixtures = json.loads((fixture_root / "fixtures.json").read_text())
        assert {case["id"] for case in report["cases"]} == {fixture["id"] for fixture in fixtures["cases"]}
        assert {case["operationId"] for case in report["cases"]} == {fixture["operationId"] for fixture in fixtures["cases"]}
        assert report["sha256"] == hashlib.sha256((repository / "docs/openapi.yaml").read_bytes()).hexdigest()
    finally:
        fixture_server.terminate()
        fixture_server.communicate(timeout=10)


@pytest.mark.parametrize("python_version", ["3.10", "3.11", "3.12"])
def test_optional_plugin_starts_without_sdk_and_fails_clearly_when_enabled(tmp_path: Path, python_version: str) -> None:
    repository = Path(__file__).resolve().parents[2]
    interpreter, environment = clean_consumer(tmp_path, python_version)
    command = [interpreter, str(repository / "examples/sdk-parity/python_plugin.py"), "--startup-only"]
    disabled = subprocess.run(command, cwd=tmp_path, env=environment, capture_output=True, text=True)
    assert disabled.returncode == 0, disabled.stderr
    assert json.loads(disabled.stdout) == {"enabled": False}
    environment["LLM_PROXY_API_KEY"] = "local-tenant-key"
    enabled = subprocess.run(command, cwd=tmp_path, env=environment, capture_output=True, text=True)
    assert enabled.returncode != 0
    assert "install llm-proxy-client" in enabled.stderr
    assert "local-tenant-key" not in enabled.stderr


@pytest.mark.parametrize("python_version", ["3.11", "3.12"])
def test_optional_plugin_validates_configuration_and_uses_installed_sdk(
    tmp_path: Path, built_packages: tuple[Path, Path], python_version: str,
) -> None:
    repository = Path(__file__).resolve().parents[2]
    interpreter, environment = clean_consumer(tmp_path, python_version, built_packages[0])
    command = [interpreter, str(repository / "examples/sdk-parity/python_plugin.py")]
    models = {"models": [{
        "model_name": "requested-model", "aliases": ["proxy-reviewer"], "context_window": 32000,
        "max_output_tokens": 4096, "intelligence_score": 15, "default_reasoning_effort": "high",
    }]}
    catalog = tmp_path / "llm_proxy_models.json"
    catalog.write_text(json.dumps(models))
    captured: list[dict[str, object]] = []

    class Handler(BaseHTTPRequestHandler):
        def do_POST(self) -> None:
            captured.append({
                "path": self.path, "auth": self.headers.get("Authorization"),
                "budget": self.headers.get("X-LLM-Proxy-Request-Timeout-Seconds"),
                "body": json.loads(self.rfile.read(int(self.headers["Content-Length"]))),
            })
            self.send_response(200)
            self.send_header("Content-Type", "text/plain; charset=utf-8")
            self.send_header("X-LLM-Proxy-Completion-State", "completed")
            self.send_header("X-LLM-Proxy-Request-Id", "request-local")
            self.send_header("X-LLM-Proxy-Resolved-Provider", "actual-provider")
            self.send_header("X-LLM-Proxy-Resolved-Model", "actual-model")
            if len(captured) == 1:
                self.send_header("X-LLM-Proxy-Request-Tokens", "7")
                self.send_header("X-LLM-Proxy-Response-Tokens", "3")
                self.send_header("X-LLM-Proxy-Total-Tokens", "10")
            self.end_headers()
            self.wfile.write("résultat".encode())

        def log_message(self, *_args: object) -> None:
            pass

    with service(Handler) as origin:
        environment.update({
            "LLM_PROXY_API_KEY": "local-tenant-key", "LLM_PROXY_BASE_URL": origin,
            "LLM_PROXY_REQUEST_TIMEOUT_SECONDS": "9", "LLM_PROXY_MODELS_CONFIG_PATH": str(catalog),
            "LLM_PROXY_PROVIDER": "selected-provider",
        })
        for changes, diagnostic in [
            ({"LLM_PROXY_REQUEST_TIMEOUT_SECONDS": ""}, "LLM_PROXY_REQUEST_TIMEOUT_SECONDS"),
            ({"LLM_PROXY_REQUEST_TIMEOUT_SECONDS": "0"}, "LLM_PROXY_REQUEST_TIMEOUT_SECONDS"),
            ({"LLM_PROXY_BASE_URL": "file:///unavailable"}, "base_url"),
            ({"LLM_PROXY_MODELS_CONFIG_PATH": str(tmp_path / "missing.json")}, "LLM_PROXY_MODELS_CONFIG_PATH"),
            ({"LLM_PROXY_ALLOWED_MODELS": "missing-model"}, "LLM_PROXY_ALLOWED_MODELS"),
        ]:
            invalid = subprocess.run(command + ["--startup-only"], cwd=tmp_path, env={**environment, **changes}, capture_output=True, text=True)
            assert invalid.returncode != 0
            assert diagnostic in invalid.stderr
            assert "local-tenant-key" not in invalid.stderr
        for invalid_catalog in ['{"models": []}', '{"models": [null]}', '{invalid']:
            catalog.write_text(invalid_catalog)
            invalid = subprocess.run(command + ["--startup-only"], cwd=tmp_path, env=environment, capture_output=True, text=True)
            assert invalid.returncode != 0
            assert "LLM_PROXY_MODELS_CONFIG_PATH" in invalid.stderr
        catalog.write_text(json.dumps(models))
        startup = subprocess.run(command + ["--startup-only"], cwd=tmp_path, env=environment, capture_output=True, text=True)
        assert startup.returncode == 0, startup.stderr
        assert json.loads(startup.stdout) == {"enabled": True}
        assert captured == []
        explicit = subprocess.run(
            command + ["--model", "proxy-reviewer", "--max-tokens", "17", "--reasoning-effort", "low"],
            cwd=tmp_path, env={**environment, "LLM_PROXY_ALLOWED_MODELS": "proxy-reviewer"}, capture_output=True, text=True,
        )
        assert explicit.returncode == 0, explicit.stderr
        result = json.loads(explicit.stdout)
        assert result["text"] == "résultat"
        assert result["metadata"] == {
            "request_id": "request-local", "resolved_provider": "actual-provider", "resolved_model": "actual-model",
            "state": "completed", "input_tokens": 7, "output_tokens": 3, "total_tokens": 10,
        }
        environment.pop("LLM_PROXY_PROVIDER")
        default = subprocess.run(command, cwd=tmp_path, env=environment, capture_output=True, text=True)
        assert default.returncode == 0, default.stderr
        metadata = json.loads(default.stdout)["metadata"]
        assert metadata["resolved_model"] == "actual-model"
        assert metadata["input_tokens"] is metadata["output_tokens"] is metadata["total_tokens"] is None
        catalog_default = subprocess.run(
            command + ["--model", "requested-model"], cwd=tmp_path,
            env={**environment, "LLM_PROXY_ALLOWED_MODELS": "proxy-reviewer"}, capture_output=True, text=True,
        )
        assert catalog_default.returncode == 0, catalog_default.stderr
        denied = subprocess.run(command + ["--model", "not-configured"], cwd=tmp_path, env=environment, capture_output=True, text=True)
        assert denied.returncode != 0
        assert "host JSON catalog" in denied.stderr
        restricted_default = subprocess.run(
            command, cwd=tmp_path, env={**environment, "LLM_PROXY_ALLOWED_MODELS": "proxy-reviewer"}, capture_output=True, text=True,
        )
        assert restricted_default.returncode != 0
        assert "LLM_PROXY_ALLOWED_MODELS" in restricted_default.stderr
    assert len(captured) == 3
    assert captured[0]["path"] == "/v2?format=text%2Fplain&provider=selected-provider"
    assert captured[1]["path"] == captured[2]["path"] == "/v2?format=text%2Fplain"
    assert all(request["auth"] == "Bearer local-tenant-key" and request["budget"] == "9" for request in captured)
    assert captured[0]["body"] == {
        "messages": [{"role": "user", "content": "Reply with Hello."}], "model": "requested-model",
        "max_tokens": 17, "reasoning_effort": "low", "web_search": False,
    }
    assert captured[1]["body"] == {"messages": [{"role": "user", "content": "Reply with Hello."}], "web_search": False}
    assert captured[2]["body"] == {
        "messages": [{"role": "user", "content": "Reply with Hello."}], "model": "requested-model",
        "max_tokens": 4096, "reasoning_effort": "high", "web_search": False,
    }
    assert json.loads(catalog.read_text()) == models


def test_optional_plugin_rejects_incompatible_python_sdk_install(tmp_path: Path, built_packages: tuple[Path, Path]) -> None:
    interpreter, environment = clean_consumer(tmp_path, "3.10")
    uv = shutil.which("uv")
    assert uv is not None
    install = subprocess.run(
        [uv, "pip", "install", "--offline", "--python", interpreter, str(built_packages[0])],
        cwd=tmp_path, env=environment, capture_output=True, text=True,
    )
    assert install.returncode != 0
    assert "Python" in install.stderr and ">=3.11" in install.stderr
