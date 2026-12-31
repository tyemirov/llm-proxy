"""Public contract tests for the llm_proxy_client package."""

from __future__ import annotations

import json
import os
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from dataclasses import dataclass, fields
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from typing import Any

import pytest
import yaml

from llm_proxy_client import (
    Client,
    ClientHTTPResponse,
    ClientConfig,
    ClientAspectRatioImageInput,
    ClientMessage,
    ClientMessagesRequest,
    ClientMediaOperationInput,
    ClientMediaVoiceQuery,
    ClientStructuredOutput,
    FinancialQuoteInput,
    LLMProxyClientError,
    LLMProxyHTTPError,
    LLMProxyModelProfileError,
    LLMProxyRequestPendingError,
    LLMProxyTransportError,
    audio_asset_attachment,
    audio_attachment,
    image_asset_attachment,
    image_attachment,
)

REPOSITORY_ROOT = Path(__file__).resolve().parents[2]
CANONICAL_OPENAPI_PATH = REPOSITORY_ROOT / "docs" / "openapi.yaml"


def test_media_attachment_constructors_serialize_inline_and_asset_union_variants() -> None:
    """Image and audio constructors emit exactly one attachment union variant."""

    inline_data = b"inline-image"
    inline = image_attachment(inline_data, " IMAGE/PNG ")
    asset = audio_asset_attachment(
        "ast_0123456789abcdef0123456789abcdef",
        "audio/wav",
    )
    message = ClientMessage(role="user", content="inspect", attachments=(inline, asset))
    body = message.body()
    assert body["attachments"][0] == {
        "type": "image",
        "mime_type": "IMAGE/PNG",
        "data": "aW5saW5lLWltYWdl",
    }
    assert body["attachments"][1] == {
        "type": "audio",
        "mime_type": "audio/wav",
        "asset_id": "ast_0123456789abcdef0123456789abcdef",
    }
    with pytest.raises(LLMProxyClientError, match="attachments require user role"):
        ClientMessage(role="assistant", content="invalid", attachments=(inline,))


@pytest.mark.parametrize("mime_type", ["audio/mp4", "audio/m4a"])
def test_audio_attachments_preserve_recording_mime_type(mime_type: str) -> None:
    asset_id = "ast_0123456789abcdef0123456789abcdef"
    assert audio_attachment(b"audio", mime_type).body() == {
        "type": "audio", "mime_type": mime_type, "data": "YXVkaW8=",
    }
    assert audio_asset_attachment(asset_id, mime_type).body() == {
        "type": "audio", "mime_type": mime_type, "asset_id": asset_id,
    }


def test_client_serializes_kimi_k3_image_and_reasoning_selection(running_server: RunningServer) -> None:
    """The Python client sends one canonical Kimi K3 image request."""

    client = Client(ClientConfig(base_url=running_server.url, secret="test-secret", provider="moonshot"))
    response = client.post_messages(
        ClientMessagesRequest(
            messages=(
                ClientMessage(
                    role="user",
                    content="Inspect.",
                    attachments=(image_attachment(b"kimi-image", "image/webp"),),
                ),
            ),
            model="kimi-k3",
            reasoning_effort="max",
        )
    )

    captured_request = CapturingHandler.captured_request
    assert response == "reviewed"
    assert urllib.parse.parse_qs(urllib.parse.urlparse(captured_request.path).query)["provider"] == ["moonshot"]
    assert captured_request.body is not None
    assert captured_request.body["model"] == "kimi-k3"
    assert captured_request.body["reasoning_effort"] == "max"
    assert captured_request.body["messages"][0]["attachments"][0]["mime_type"] == "image/webp"


@pytest.mark.parametrize(("declaration", "returned", "mismatch"), [
    ("IMAGE/PNG", "image/png", "image/jpeg"),
    ("image/png", "Image/PNG", None),
    ("Audio/X-Future; profile=MixedCase", "Audio/X-Future; profile=MixedCase", "Audio/X-Future; profile=mixedcase"),
])
def test_client_upload_asset_validates_exact_response_without_exposing_bytes(
    declaration: str, returned: str, mismatch: str | None,
) -> None:
    """The asset client sends exact bytes and validates the semantic record."""

    data = b"\x00\xff\x03"

    response_declaration: str | None = returned

    def opener(request: urllib.request.Request, *, timeout: float | None = None) -> ClientHTTPResponse:
        assert request.full_url.endswith("/model/v1/assets")
        assert request.data == data
        assert request.headers["Content-type"] == declaration
        assert request.headers["Authorization"] == "Bearer sekret"
        assert set(request.headers) == {"Content-type", "Authorization"}
        return ClientHTTPResponse(201, json.dumps(
            {
                "asset_id": "ast_0123456789abcdef0123456789abcdef",
                "mime_type": response_declaration,
                "size_bytes": len(data),
                "state": "available",
                "created_at": "2026-08-11T10:00:00Z",
                "expires_at": "2026-08-13T10:00:00Z",
            }
        ))

    client = Client(ClientConfig(base_url="https://proxy.example/v2", secret="sekret"), opener=opener)
    asset = client.upload_asset(data, f" \t{declaration} \t")
    assert asset.asset_id == "ast_0123456789abcdef0123456789abcdef"
    assert asset.mime_type == returned
    assert image_asset_attachment(asset.asset_id, asset.mime_type).body()["asset_id"] == asset.asset_id
    response_declaration = mismatch
    with pytest.raises(LLMProxyTransportError, match="invalid asset response"):
        client.upload_asset(data, declaration)


@pytest.mark.parametrize("query", ["", "?key=obsolete&key=duplicate"])
@pytest.mark.parametrize("mime_type", [
    "image/jpeg", "image/png", "image/webp", "audio/m4a", "audio/mp4", "audio/mpeg", "audio/wav",
    "audio/x-future", "audio/flac", "audio/ogg", "video/mp4", "video/webm", "application/json", "application/x-subrip", "application/octet-stream",
])
def test_client_upload_asset_uses_bearer_authentication_over_http(query: str, mime_type: str) -> None:
    data = b"asset-image"

    class AssetHandler(BaseHTTPRequestHandler):
        def do_POST(self) -> None:
            if "key" in urllib.parse.parse_qs(urllib.parse.urlparse(self.path).query) or self.headers.get("Authorization") != "Bearer sekret":
                self.send_error(403)
                return
            assert self.path == "/model/v1/assets"
            assert self.headers["Content-Type"] == mime_type
            assert self.rfile.read(int(self.headers["Content-Length"])) == data
            body = json.dumps({
                "asset_id": "ast_0123456789abcdef0123456789abcdef",
                "mime_type": mime_type, "size_bytes": len(data), "state": "available",
                "created_at": "2026-08-11T10:00:00Z", "expires_at": "2026-08-13T10:00:00Z",
            }).encode()
            self.send_response(201)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

    server = ThreadingHTTPServer(("127.0.0.1", 0), AssetHandler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        client = Client(ClientConfig(base_url=f"http://127.0.0.1:{server.server_port}/v2{query}", secret="sekret"))
        asset = client.upload_asset(data, mime_type)
        assert asset.size_bytes == len(data)
        assert asset.mime_type == mime_type
    finally:
        server.shutdown()
        server.server_close()
        thread.join()


@pytest.mark.parametrize("mime_type", [
    "audio/x-future", "audio/ogg", "video/mp4", "image/gif", "Audio/X-Future; profile=MixedCase",
    "invalid", "audio/wav, audio/mpeg", ";leading", "audio/x-future; name=音",
])
def test_api_decides_attachment_types(mime_type: str) -> None:
    asset_id = "ast_0123456789abcdef0123456789abcdef"
    for inline, stored in ((audio_attachment, audio_asset_attachment), (image_attachment, image_asset_attachment)):
        assert inline(b"data", mime_type).body()["mime_type"] == mime_type
        assert stored(asset_id, mime_type).body()["mime_type"] == mime_type


def test_stored_attachment_preserves_media_mismatch_from_api(running_server: RunningServer) -> None:
    CapturingHandler.response_status = 400
    CapturingHandler.response_body = '{"error":{"code":"asset_mime_mismatch"}}'
    client = Client(ClientConfig(base_url=running_server.url, secret="test-secret"))
    asset_id = "ast_0123456789abcdef0123456789abcdef"
    declaration = "Audio/X-Future; profile=MixedCase"
    message = ClientMessage(role="user", content="listen", attachments=(
        audio_attachment(b"\x00\xff\x03", "invalid"), audio_asset_attachment(asset_id, declaration),
    ))
    with pytest.raises(LLMProxyHTTPError) as failure:
        client.post_messages(ClientMessagesRequest(messages=(message,)))
    body = CapturingHandler.captured_request.body
    assert body is not None
    assert body["messages"][0]["attachments"] == [
        {"type": "audio", "mime_type": "invalid", "data": "AP8D"},
        {"type": "audio", "mime_type": declaration, "asset_id": asset_id},
    ]
    assert failure.value.status_code == 400
    assert failure.value.proxy_error_code == "asset_mime_mismatch"
    assert failure.value.body == CapturingHandler.response_body


@pytest.mark.parametrize("mime_type", ["", " \t ", "audio/wav\r\nX-Extra: value", "\vaudio/wav", "audio/wav\x00", "audio/wav\x7f"])
def test_media_type_requires_a_nonblank_safe_declaration(mime_type: str) -> None:
    client = Client(ClientConfig(base_url="https://proxy.invalid", secret="private-key"))
    with pytest.raises(LLMProxyClientError, match="MIME type"):
        client.upload_asset(b"data", mime_type)
    with pytest.raises(LLMProxyClientError, match="MIME type"):
        audio_attachment(b"data", mime_type)


def test_upload_rejects_unencodable_header_before_transport() -> None:
    def opener(request: urllib.request.Request, *, timeout: float | None = None) -> ClientHTTPResponse:
        pytest.fail("unencodable upload header reached transport")

    client = Client(ClientConfig(base_url="https://proxy.invalid", secret="private-key"), opener=opener)
    with pytest.raises(LLMProxyClientError, match="MIME type"):
        client.upload_asset(b"data", "audio/x-future; name=音")


def test_image_preview_resources_over_http() -> None:
    """The client reads previews and rejects invalid preview references."""

    response: dict[str, Any] = {
        "operation_id": "mop_0123456789abcdef0123456789abcdef",
        "capability": "image.generate", "provider": "openai", "model": "gpt-image-2",
        "catalog_revision": "fixture", "state": "running", "cancellation_state": "not_requested",
        "outputs": [], "cost": {"available": False},
        "accepted_at": "2026-09-10T20:00:00Z", "updated_at": "2026-09-10T20:00:00Z", "deadline_at": "2026-09-10T20:15:00Z",
    }
    preview = {"asset_id": "ast_0123456789abcdef0123456789abcdef", "mime_type": "Image/X-Future; profile=MixedCase", "size_bytes": 100, "output_ordinal": 0, "partial_ordinal": 0}
    response["partial_outputs"] = [preview]

    class PreviewHandler(BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            assert self.headers.get("Authorization") == "Bearer preview-client"
            assert self.path == "/model/v1/operations/mop_0123456789abcdef0123456789abcdef"
            body = json.dumps(response).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

    server = ThreadingHTTPServer(("127.0.0.1", 0), PreviewHandler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        client = Client(ClientConfig(base_url=f"http://127.0.0.1:{server.server_port}", secret="preview-client"))
        operation = client.get_media_operation(response["operation_id"])
        assert len(operation.partial_outputs) == 1
        assert operation.partial_outputs[0].asset_id == preview["asset_id"]
        assert operation.partial_outputs[0].mime_type == preview["mime_type"]
        assert operation.partial_outputs[0].output_ordinal == 0
        assert operation.partial_outputs[0].partial_ordinal == 0
        output = {"asset_id": preview["asset_id"], "mime_type": "image/x-future", "size_bytes": 100, "ordinal": 0}
        response["outputs"] = [output]
        assert client.get_media_operation(response["operation_id"]).outputs[0].mime_type == "image/x-future"
        response["outputs"] = [output | {"mime_type": " "}]
        with pytest.raises(LLMProxyTransportError):
            client.get_media_operation(response["operation_id"])
        response["outputs"] = []
        response["previous_operation_id"] = "mop_abcdef0123456789abcdef0123456789"
        assert client.get_media_operation(response["operation_id"]).previous_operation_id == response["previous_operation_id"]
        for parent in ("resp_native", "", None, True):
            response["previous_operation_id"] = parent
            with pytest.raises(LLMProxyTransportError):
                client.get_media_operation(response["operation_id"])
        del response["previous_operation_id"]
        for change in ({"asset_id": "file_native"}, {"mime_type": " "}, {"mime_type": 1}, {"size_bytes": 0},
                       {"size_bytes": True}, {"output_ordinal": -1}, {"partial_ordinal": -1},
                       {"partial_ordinal": True}, {"provider_id": "private"}):
            response["partial_outputs"] = [preview | change]
            with pytest.raises(LLMProxyTransportError):
                client.get_media_operation(response["operation_id"])
        response["partial_outputs"] = [preview, preview]
        with pytest.raises(LLMProxyTransportError):
            client.get_media_operation(response["operation_id"])
        response["partial_outputs"] = "invalid"
        with pytest.raises(LLMProxyTransportError):
            client.get_media_operation(response["operation_id"])
        response["partial_outputs"], response["state"] = [], "failed"
        for error, categories in (
            ({"code": "provider_error"}, ()),
            ({"code": "image_moderation_output", "moderation_categories": ["violence", "sexual"]}, ("violence", "sexual")),
        ):
            response["error"] = error
            failed = client.get_media_operation(response["operation_id"])
            assert (failed.error_code, failed.moderation_categories) == (error["code"], categories)
        for categories in ("violence", [1], None):
            response["error"] = {"code": "image_moderation_output", "moderation_categories": categories}
            with pytest.raises(LLMProxyTransportError):
                client.get_media_operation(response["operation_id"])
    finally:
        server.shutdown()
        server.server_close()
        thread.join()


def test_client_uses_typed_durable_media_and_voice_resources() -> None:
    """The Python client uses authenticated canonical media resources."""

    responses = iter(
        (
            json.dumps(
                {
                    "operation_id": "mop_0123456789abcdef0123456789abcdef",
                    "capability": "audio.transcribe",
                    "provider": "dictator",
                    "model": "dictator-speech-v1",
                    "catalog_revision": "sha256-revision",
                    "state": "queued",
                    "cancellation_state": "not_requested",
                    "outputs": [],
                    "cost": {"available": False, "reason": "exact_price_unavailable"},
                    "accepted_at": "2026-09-10T20:00:00Z",
                    "updated_at": "2026-09-10T20:00:00Z",
                    "deadline_at": "2026-09-10T20:15:00Z",
                }
            ),
            json.dumps(
                {
                    "has_more": False, "next_cursor": None, "total_count": None,
 "voices": [
                        {
                            "voice_id": "voi_0123456789abcdef0123456789abcdef",
                            "provider": "dictator",
                            "mode": "preset",
                            "language": "ru",
                            "display_name": "Baya",
                            "default": True,
                            "sample_rates": [24000],
                            "default_sample_rate": 24000,
 "description": None, "category": None, "labels": {}, "high_quality_base_model_ids": [], "verified_languages": [], "preview": None,
                        }
                    ]
                }
            ),
            json.dumps(
                {
                    "voice_id": "voi_0123456789abcdef0123456789abcdef",
                    "provider": "dictator",
                    "mode": "preset",
                    "language": "ru",
                    "display_name": "Baya",
                    "default": True,
                    "sample_rates": [24000],
                    "default_sample_rate": 24000,
 "description": None, "category": None, "labels": {}, "high_quality_base_model_ids": [], "verified_languages": [], "preview": None,
                }
            ),
        )
    )
    requests: list[urllib.request.Request] = []

    def opener(request: urllib.request.Request, *, timeout: float | None = None) -> ClientHTTPResponse:
        requests.append(request)
        return ClientHTTPResponse(200, next(responses))

    client = Client(ClientConfig(base_url="https://proxy.example/v2", secret="sekret"), opener=opener)
    operation = client.create_media_operation(
        "transcribe-1",
        ClientMediaOperationInput(
            capability="audio.transcribe",
            provider="dictator",
            model="dictator-speech-v1",
            input={"asset_id": "ast_0123456789abcdef0123456789abcdef"},
            controls={"language": "ru"},
        ),
    )
    voices = client.get_media_voices(ClientMediaVoiceQuery(provider="dictator")).voices
    voice = client.get_media_voice(voices[0].voice_id)

    assert operation.state == "queued"
    assert voice.display_name == "Baya"
    assert [request.get_method() for request in requests] == ["POST", "GET", "GET"]
    assert requests[0].full_url == "https://proxy.example/model/v1/operations"
    assert requests[0].headers["Authorization"] == "Bearer sekret"
    assert requests[0].headers["Idempotency-key"] == "transcribe-1"
    assert json.loads(requests[0].data or b"") == {
        "capability": "audio.transcribe",
        "provider": "dictator",
        "model": "dictator-speech-v1",
        "input": {"asset_id": "ast_0123456789abcdef0123456789abcdef"},
        "controls": {"language": "ru"},
    }
    assert requests[1].full_url == "https://proxy.example/model/v1/voices?provider=dictator"
    assert requests[2].full_url.endswith("/model/v1/voices/voi_0123456789abcdef0123456789abcdef")


@pytest.mark.parametrize("resources,valid", [
    ([], True),
    ([{"provider": "speech", "kind": "voices"}], True),
    ([{"provider": "heygen", "kind": "account"}], True),
    (None, False),
    ([{"provider": "speech", "kind": "unknown"}], False),
    ([{"provider": "", "kind": "voices"}], False),
    ([{"provider": "speech", "kind": "voices", "transport": "private"}], False),
    ([{"provider": "speech", "kind": "voices"}] * 2, False),
])
def test_provider_resources_use_server_resource_path(resources: Any, valid: bool) -> None:
    """The official client reads the resource declared by the server contract."""

    contract = yaml.safe_load((Path(__file__).resolve().parents[2] / "docs/openapi.yaml").read_text())
    assert "/model/v1/capabilities" in contract["paths"]

    class Handler(BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            valid = self.path == "/model/v1/capabilities" and self.headers.get("Authorization") == "Bearer tenant-secret"
            body = json.dumps({"catalog_revision": "current", "routes": [], "services": [], "resources": resources}).encode()
            self.send_response(200 if valid else 404)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, format: str, *args: Any) -> None:
            pass

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    worker = threading.Thread(target=server.serve_forever, daemon=True)
    worker.start()
    try:
        client = Client(ClientConfig(base_url=f"http://127.0.0.1:{server.server_port}/v2", secret="tenant-secret"))
        if valid:
            result = client.get_media_capabilities()
            assert result.catalog_revision == "current"
            assert len(result.resources) == len(resources)
        else:
            with pytest.raises(LLMProxyTransportError):
                client.get_media_capabilities()
    finally:
        server.shutdown()
        server.server_close()
        worker.join()


def test_client_reads_media_capabilities_and_waits_for_terminal_operation() -> None:
    """Capability discovery and operation waiting use the canonical authenticated resources."""

    operation = {
        "operation_id": "mop_0123456789abcdef0123456789abcdef",
        "capability": "audio.transcribe",
        "provider": "dictator",
        "model": "dictator-speech-v1",
        "catalog_revision": "sha256-revision",
        "state": "queued",
        "cancellation_state": "not_requested",
        "outputs": [],
        "cost": {"available": False, "reason": "exact_price_unavailable"},
        "accepted_at": "2026-09-10T20:00:00Z",
        "updated_at": "2026-09-10T20:00:00Z",
        "deadline_at": "2026-09-10T20:15:00Z",
    }
    terminal_operation = dict(operation, state="succeeded", updated_at="2026-09-10T20:01:00Z")
    responses = iter(
        (
            json.dumps(
                {
                    "catalog_revision": "sha256-revision",
                    "services": [],
                    "resources": [{"provider": "dictator", "kind": "voices"}],
                    "routes": [
                        {
                            "capability": "audio.transcribe",
                            "provider": "dictator",
                            "model": "dictator-speech-v1",
                            "controls": [{"name": "language"}],
                            "limits": [],
                        }
                    ],
                }
            ),
            json.dumps(operation),
            json.dumps(terminal_operation),
        )
    )
    requests: list[urllib.request.Request] = []

    def opener(request: urllib.request.Request, *, timeout: float | None = None) -> ClientHTTPResponse:
        requests.append(request)
        return ClientHTTPResponse(200, next(responses))

    client = Client(ClientConfig(base_url="https://proxy.example/v2", secret="sekret"), opener=opener)
    capabilities = client.get_media_capabilities()
    assert capabilities.resources[0].provider == "dictator"
    assert capabilities.resources[0].kind == "voices"
    completed = client.wait_media_operation(
        operation["operation_id"], poll_interval_seconds=0.0001, timeout_seconds=1
    )

    assert capabilities.routes[0].capability == "audio.transcribe"
    assert completed.state == "succeeded"
    assert [request.full_url for request in requests] == [
        "https://proxy.example/model/v1/capabilities",
        "https://proxy.example/model/v1/operations/mop_0123456789abcdef0123456789abcdef",
        "https://proxy.example/model/v1/operations/mop_0123456789abcdef0123456789abcdef",
    ]
    assert all(request.headers["Authorization"] == "Bearer sekret" for request in requests)


@dataclass
class CapturedRequest:
    """Captured request data from the local test server."""

    method: str = ""
    path: str = ""
    accept: str = ""
    content_type: str = ""
    request_timeout: str = ""
    authorization: str = ""
    idempotency_key: str = ""
    preference: str = ""
    execution_mode: str = ""
    body: dict[str, Any] | None = None


class CapturingHandler(BaseHTTPRequestHandler):
    """HTTP handler that captures the request and returns a configured body."""

    captured_request = CapturedRequest()
    captured_requests: list[CapturedRequest] = []
    response_status = 200
    response_body = "reviewed"
    response_delay_seconds = 0.0

    def do_POST(self) -> None:
        """Capture one POST request."""

        body_length = int(self.headers.get("Content-Length", "0"))
        raw_body = self.rfile.read(body_length).decode("utf-8")
        captured_request = CapturedRequest(
            method=self.command,
            path=self.path,
            accept=self.headers.get("Accept", ""),
            content_type=self.headers.get("Content-Type", ""),
            request_timeout=self.headers.get("X-LLM-Proxy-Request-Timeout-Seconds", ""),
            authorization=self.headers.get("Authorization", ""),
            idempotency_key=self.headers.get("Idempotency-Key", ""),
            preference=self.headers.get("Prefer", ""),
            execution_mode=self.headers.get("X-LLM-Proxy-Execution-Mode", ""),
            body=json.loads(raw_body),
        )
        type(self).captured_request = captured_request
        type(self).captured_requests.append(captured_request)
        if type(self).response_delay_seconds > 0:
            time.sleep(type(self).response_delay_seconds)
        self.send_response(type(self).response_status)
        self.send_header("Content-Type", "text/plain; charset=utf-8")
        self.send_header(
            "X-LLM-Proxy-Request-Timeout-Seconds",
            captured_request.request_timeout or "360",
        )
        self.end_headers()
        try:
            self.wfile.write(type(self).response_body.encode("utf-8"))
        except BrokenPipeError:
            return

    def log_message(self, format_string: str, *arguments: object) -> None:
        """Suppress default stderr logging in tests."""


@dataclass(frozen=True)
class RunningServer:
    """Local HTTP server fixture data."""

    server: ThreadingHTTPServer
    thread: threading.Thread

    @property
    def url(self) -> str:
        """Return the local server base URL."""

        return f"http://127.0.0.1:{self.server.server_port}"

    def close(self) -> None:
        """Stop the local HTTP server."""

        self.server.shutdown()
        self.server.server_close()
        self.thread.join(timeout=1)


@pytest.fixture()
def running_server() -> RunningServer:
    """Start a local HTTP server for client contract tests."""

    CapturingHandler.captured_request = CapturedRequest()
    CapturingHandler.captured_requests = []
    CapturingHandler.response_status = 200
    CapturingHandler.response_body = "reviewed"
    CapturingHandler.response_delay_seconds = 0.0
    server = ThreadingHTTPServer(("127.0.0.1", 0), CapturingHandler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    running = RunningServer(server=server, thread=thread)
    try:
        yield running
    finally:
        running.close()


def read_model_profile(profile_path: str) -> str:
    """Read one application-owned model profile as UTF-8 text."""

    return Path(profile_path).read_text(encoding="utf-8")


def replace_model_profile(profile_path: Path, profile_document: str) -> None:
    """Atomically replace one application-owned profile document."""

    replacement_path = profile_path.with_name("next-model.json")
    replacement_path.write_text(profile_document, encoding="utf-8")
    os.replace(replacement_path, profile_path)


def canonical_openapi_document() -> dict[str, Any]:
    """Load the sole committed HTTP contract."""

    document = yaml.safe_load(CANONICAL_OPENAPI_PATH.read_text(encoding="utf-8"))
    assert isinstance(document, dict)
    assert document["openapi"] == "3.1.0"
    return document


def resolve_openapi_reference(document: dict[str, Any], value: dict[str, Any]) -> dict[str, Any]:
    """Resolve one local OpenAPI reference."""

    reference = value.get("$ref")
    if reference is None:
        return value
    assert isinstance(reference, str) and reference.startswith("#/")
    resolved: Any = document
    for encoded_segment in reference.removeprefix("#/").split("/"):
        segment = encoded_segment.replace("~1", "/").replace("~0", "~")
        assert isinstance(resolved, dict)
        resolved = resolved[segment]
    assert isinstance(resolved, dict)
    return resolved


def canonical_v2_operation(document: dict[str, Any]) -> dict[str, Any]:
    """Return the canonical v2 POST operation."""

    operation = document["paths"]["/v2"]["post"]
    assert isinstance(operation, dict)
    return operation


def assert_python_v2_request_conforms_to_openapi(captured_request: CapturedRequest) -> None:
    """Prove the Python package's real serialized request uses the canonical v2 shape."""

    document = canonical_openapi_document()
    operation = canonical_v2_operation(document)
    request_body = resolve_openapi_reference(document, operation["requestBody"])
    media_contract = request_body["content"]["application/json"]
    request_schema = resolve_openapi_reference(document, media_contract["schema"])
    contract_body_fields = set(request_schema["properties"])
    client_body_fields = {
        client_field.name
        for client_field in fields(ClientMessagesRequest)
        if client_field.name not in {"request_timeout_seconds", "idempotency_key", "respond_async", "store", "execution_mode"}
    }
    assert client_body_fields == contract_body_fields
    assert captured_request.body is not None
    assert set(captured_request.body).issubset(contract_body_fields)
    assert set(request_schema["required"]).issubset(captured_request.body)
    assert request_schema["additionalProperties"] is False
    assert isinstance(captured_request.body["web_search"], bool)

    declared_query_fields: set[str] = set()
    for raw_parameter in operation["parameters"]:
        parameter = resolve_openapi_reference(document, raw_parameter)
        if parameter["in"] == "query":
            declared_query_fields.add(parameter["name"])
    parsed_path = urllib.parse.urlparse(captured_request.path)
    actual_query_fields = set(urllib.parse.parse_qs(parsed_path.query))
    assert {"provider", "format"}.issubset(declared_query_fields)
    assert "key" not in declared_query_fields
    assert captured_request.authorization == "Bearer test-secret"
    assert contract_body_fields.isdisjoint(actual_query_fields)


def canonical_v2_response_statuses() -> set[int]:
    """Return every explicitly documented v2 response status."""

    responses = canonical_v2_operation(canonical_openapi_document())["responses"]
    return {int(status_code) for status_code in responses}


def test_canonical_openapi_declares_web_search_query_as_boolean() -> None:
    """The query contract uses one canonical boolean instead of textual aliases."""

    document = canonical_openapi_document()
    web_search_schema = document["components"]["parameters"]["WebSearch"]["schema"]

    assert web_search_schema == {"type": "boolean"}


def test_client_posts_v2_body_and_preserves_non_body_query(running_server: RunningServer) -> None:
    """The public client sends v2 messages in the body and auth in a bearer header."""

    client = Client(
        ClientConfig(
            base_url=(
                f"{running_server.url}/review?"
                "prompt=old&model=old&max_tokens=9&reasoning_effort=old&web_search=true&provider=gemini&keep=1"
            ),
            secret="test-secret",
        )
    )

    response_text = client.post_messages(
        ClientMessagesRequest(
            messages=(ClientMessage(role="user", content="Проверить текст"),),
            model="gpt-5.5",
            request_timeout_seconds=27,
        )
    )

    captured_request = CapturingHandler.captured_request
    parsed_path = urllib.parse.urlparse(captured_request.path)
    query_values = urllib.parse.parse_qs(parsed_path.query)
    assert response_text == "reviewed"
    assert captured_request.method == "POST"
    assert captured_request.accept == "text/plain"
    assert captured_request.content_type == "application/json; charset=utf-8"
    assert captured_request.request_timeout == "27"
    assert parsed_path.path == "/review/v2"
    assert "key" not in query_values
    assert CapturingHandler.captured_request.authorization == "Bearer test-secret"
    assert query_values["format"] == ["text/plain"]
    assert query_values["provider"] == ["gemini"]
    assert query_values["keep"] == ["1"]
    for stripped_query_key in ("prompt", "model", "max_tokens", "reasoning_effort", "web_search"):
        assert stripped_query_key not in query_values
    assert captured_request.body == {
        "messages": [{"role": "user", "content": "Проверить текст"}],
        "web_search": False,
        "model": "gpt-5.5",
    }
    assert_python_v2_request_conforms_to_openapi(captured_request)


def test_client_omits_model_when_request_uses_provider_default(running_server: RunningServer) -> None:
    """Blank request model is omitted while the selected provider stays in the URL."""

    client = Client(
        ClientConfig(
            base_url=f"{running_server.url}/review?provider=gemini&model=stale&keep=1",
            secret="test-secret",
        )
    )

    response_text = client.post_messages(
        ClientMessagesRequest(messages=(ClientMessage(role="user", content="Use provider default"),))
    )

    captured_request = CapturingHandler.captured_request
    parsed_path = urllib.parse.urlparse(captured_request.path)
    query_values = urllib.parse.parse_qs(parsed_path.query)
    assert response_text == "reviewed"
    assert parsed_path.path == "/review/v2"
    assert query_values["provider"] == ["gemini"]
    assert "model" not in query_values
    assert captured_request.request_timeout == ""
    assert captured_request.preference == ""
    assert captured_request.execution_mode == ""
    assert captured_request.body == {
        "messages": [{"role": "user", "content": "Use provider default"}],
        "web_search": False,
    }


def test_client_submits_async_structured_messages(running_server: RunningServer) -> None:
    CapturingHandler.response_status = 202
    CapturingHandler.response_body = json.dumps({
        "state": "dispatched",
        "proxy_request_id": "proxy-async",
        "started_at": "2026-11-30T01:00:00Z",
        "updated_at": "2026-11-30T01:00:00Z",
        "elapsed_seconds": 0,
    })
    client = Client(ClientConfig(base_url=running_server.url, secret="test-secret"))
    request = ClientMessagesRequest(
        messages=(ClientMessage(role="user", content="review"),),
        structured_output=ClientStructuredOutput(schema={"type": "object"}),
        idempotency_key="review:async-submit",
        respond_async=True,
        execution_mode="foreground",
    )

    with pytest.raises(LLMProxyRequestPendingError) as pending:
        client.post_messages(request)
    assert pending.value.snapshot.proxy_request_id == "proxy-async"
    captured = CapturingHandler.captured_request
    assert captured.preference == "respond-async"
    assert captured.execution_mode == "foreground"
    assert captured.idempotency_key == request.idempotency_key
    assert captured.request_timeout == ""
    assert_python_v2_request_conforms_to_openapi(captured)

    with pytest.raises(LLMProxyClientError, match="quoted native requires"):
        FinancialQuoteInput.native("a" * 64, "openai", request)


def test_execution_mode_requires_native_structured_request() -> None:
    messages = (ClientMessage(role="user", content="review"),)
    with pytest.raises(LLMProxyClientError, match="execution_mode"):
        ClientMessagesRequest(messages=messages, execution_mode="foreground")
    request = ClientMessagesRequest(
        messages=messages, structured_output=ClientStructuredOutput(schema={"type": "object"}),
        idempotency_key="mode", execution_mode="background",
    )
    with pytest.raises(LLMProxyClientError, match="quoted native requires"):
        FinancialQuoteInput.native("a" * 64, "openai", request)


def test_client_reloads_atomically_replaced_model_profile(running_server: RunningServer, tmp_path: Path) -> None:
    """One client reads the profile that exists at each outbound request."""

    profile_path = tmp_path / "current-model.json"
    replace_model_profile(profile_path, '{"provider":"gemini","model":"gemini-3.5-flash"}')
    client = Client(
        ClientConfig(
            base_url=running_server.url,
            secret="test-secret",
            model_profile_path=str(profile_path),
            model_profile_reader=read_model_profile,
        )
    )
    request = ClientMessagesRequest(messages=(ClientMessage(role="user", content="Use my selected model"),))

    assert client.post_messages(request) == "reviewed"
    replace_model_profile(profile_path, '{"provider":"openai","model":"gpt-5-mini"}')
    assert client.post_messages(request) == "reviewed"

    assert [
        (
            urllib.parse.parse_qs(urllib.parse.urlparse(captured_request.path).query)["provider"],
            captured_request.body,
        )
        for captured_request in CapturingHandler.captured_requests
    ] == [
        (
            ["gemini"],
            {
                "messages": [{"role": "user", "content": "Use my selected model"}],
                "web_search": False,
                "model": "gemini-3.5-flash",
            },
        ),
        (
            ["openai"],
            {
                "messages": [{"role": "user", "content": "Use my selected model"}],
                "web_search": False,
                "model": "gpt-5-mini",
            },
        ),
    ]


def test_client_rejects_invalid_or_competing_model_profiles_before_http(
    running_server: RunningServer, tmp_path: Path
) -> None:
    """Invalid profiles and a pinned request never reuse a prior profile or call the proxy."""

    profile_path = tmp_path / "current-model.json"
    valid_profile = '{"provider":"gemini","model":"gemini-3.5-flash"}'
    replace_model_profile(profile_path, valid_profile)
    client = Client(
        ClientConfig(
            base_url=running_server.url,
            secret="test-secret",
            model_profile_path=str(profile_path),
            model_profile_reader=read_model_profile,
        )
    )
    request = ClientMessagesRequest(messages=(ClientMessage(role="user", content="Keep the profile current"),))

    assert client.post_messages(request) == "reviewed"
    assert len(CapturingHandler.captured_requests) == 1
    invalid_profiles = [
        ('{"provider":"gemini"', "decode model_profile"),
        ('{"provider":"gemini"}', "missing model"),
        ('{"provider":"qwencloud","model":"qwen3.8-max-preview"}', "provider is retired"),
        ('{"provider":"gemini","model":"gemini-3.5-flash","secret":"forbidden"}', "unsupported field"),
        ('{"provider":"gemini","provider":"openai","model":"gpt-5-mini"}', "duplicate field"),
    ]
    for invalid_profile, expected_error in invalid_profiles:
        replace_model_profile(profile_path, invalid_profile)
        with pytest.raises(LLMProxyModelProfileError, match=expected_error):
            client.post_messages(request)
        assert len(CapturingHandler.captured_requests) == 1
        replace_model_profile(profile_path, valid_profile)

    profile_path.unlink()
    with pytest.raises(LLMProxyModelProfileError, match="read model_profile"):
        client.post_messages(request)
    assert len(CapturingHandler.captured_requests) == 1
    replace_model_profile(profile_path, valid_profile)

    pinned_request = ClientMessagesRequest(
        messages=(ClientMessage(role="user", content="Do not compete"),), model="gpt-5-mini"
    )
    with pytest.raises(LLMProxyModelProfileError, match="request model conflicts"):
        client.post_messages(pinned_request)
    assert len(CapturingHandler.captured_requests) == 1


def test_client_normalizes_model_profile_reader_failures_before_http(running_server: RunningServer) -> None:
    """Application reader failures are typed and never reach the proxy."""

    model_profile_path = "/profiles/current-model.json"

    def failing_model_profile_reader(profile_path: str) -> str:
        """Simulate an application profile-storage failure."""

        raise ValueError(f"application storage rejected {profile_path!r}")

    client = Client(
        ClientConfig(
            base_url=running_server.url,
            secret="test-secret",
            model_profile_path=model_profile_path,
            model_profile_reader=failing_model_profile_reader,
        )
    )

    with pytest.raises(LLMProxyModelProfileError, match="read model_profile") as error_info:
        client.post_messages(ClientMessagesRequest(messages=(ClientMessage(role="user", content="Keep it typed"),)))

    assert f"path={model_profile_path!r}" in str(error_info.value)
    assert "application storage rejected" in str(error_info.value)
    assert CapturingHandler.captured_requests == []


def test_client_sends_unknown_model_profile_pair_to_proxy(running_server: RunningServer, tmp_path: Path) -> None:
    """The client leaves exact provider/model validation to the proxy boundary."""

    profile_path = tmp_path / "current-model.json"
    replace_model_profile(profile_path, '{"provider":"unknown","model":"unknown-model"}')
    CapturingHandler.response_status = 400
    CapturingHandler.response_body = "unknown provider/model pair"
    client = Client(
        ClientConfig(
            base_url=running_server.url,
            secret="test-secret",
            model_profile_path=str(profile_path),
            model_profile_reader=read_model_profile,
        )
    )

    with pytest.raises(LLMProxyHTTPError) as error_info:
        client.post_messages(ClientMessagesRequest(messages=(ClientMessage(role="user", content="Route this pair"),)))

    parsed_path = urllib.parse.urlparse(CapturingHandler.captured_request.path)
    assert error_info.value.status_code == 400
    assert error_info.value.status_code in canonical_v2_response_statuses()
    assert urllib.parse.parse_qs(parsed_path.query)["provider"] == ["unknown"]
    assert CapturingHandler.captured_request.body is not None
    assert CapturingHandler.captured_request.body["model"] == "unknown-model"


def test_client_overrides_provider_and_sends_optional_v2_body_fields(running_server: RunningServer) -> None:
    """Explicit provider config overrides a provider already present in the URL."""

    client = Client(
        ClientConfig(
            base_url=f"{running_server.url}/?provider=openai&keep=1",
            secret="test-secret",
            provider="deepseek",
        )
    )

    response_text = client.post_messages(
        ClientMessagesRequest(
            messages=(
                ClientMessage(role="system", content="Be terse."),
                ClientMessage(role="user", content="Summarize"),
            ),
            web_search=True,
            max_tokens=42,
            reasoning_effort="high",
        )
    )

    captured_request = CapturingHandler.captured_request
    parsed_path = urllib.parse.urlparse(captured_request.path)
    query_values = urllib.parse.parse_qs(parsed_path.query)
    assert response_text == "reviewed"
    assert parsed_path.path == "/v2"
    assert query_values["provider"] == ["deepseek"]
    assert query_values["keep"] == ["1"]
    assert captured_request.body == {
        "messages": [
            {"role": "system", "content": "Be terse."},
            {"role": "user", "content": "Summarize"},
        ],
        "web_search": True,
        "max_tokens": 42,
        "reasoning_effort": "high",
    }
    assert_python_v2_request_conforms_to_openapi(captured_request)


def test_client_posts_v2_messages_body(running_server: RunningServer) -> None:
    """The public client can send v2 messages-only requests."""

    client = Client(ClientConfig(base_url=running_server.url, secret="test-secret"))

    response_text = client.post_messages(
        ClientMessagesRequest(
            messages=(
                ClientMessage(role="assistant", content="Hi.", order=2),
                ClientMessage(role="user", content="Hello", order=1),
            ),
            model="deepseek-flash",
            web_search=True,
        )
    )

    captured_request = CapturingHandler.captured_request
    parsed_path = urllib.parse.urlparse(captured_request.path)
    query_values = urllib.parse.parse_qs(parsed_path.query)
    assert response_text == "reviewed"
    assert parsed_path.path == "/v2"
    assert "key" not in query_values
    assert CapturingHandler.captured_request.authorization == "Bearer test-secret"
    assert captured_request.body == {
        "messages": [
            {"role": "user", "content": "Hello", "order": 1},
            {"role": "assistant", "content": "Hi.", "order": 2},
        ],
        "web_search": True,
        "model": "deepseek-flash",
    }


@pytest.mark.parametrize("store, expected", [(None, []), (False, ["false"]), (True, ["true"])])
def test_client_posts_openai_storage_as_query(running_server: RunningServer, store: bool | None, expected: list[str]) -> None:
    client = Client(ClientConfig(base_url=running_server.url, secret="test-secret", provider="openai"))
    client.post_messages(ClientMessagesRequest(messages=(ClientMessage(role="user", content="Hello"),), store=store))

    request = CapturingHandler.captured_request
    query = urllib.parse.parse_qs(urllib.parse.urlparse(request.path).query)
    assert query.get("store", []) == expected
    assert "store" not in request.body


def test_client_posts_schema_constrained_request_with_idempotency_header(running_server: RunningServer) -> None:
    """The public client binds one caller schema to one idempotency key."""

    structured_output = ClientStructuredOutput(
        schema={
            "type": "object",
            "additionalProperties": False,
            "required": ["decision"],
            "properties": {"decision": {"type": "string", "enum": ["pass", "return"]}},
        },
    )
    client = Client(ClientConfig(base_url=running_server.url, secret="test-secret", provider="openai"))

    response_text = client.post_messages(
        ClientMessagesRequest(
            messages=(ClientMessage(role="user", content="Review"),),
            model="gpt-5.5",
            structured_output=structured_output,
            idempotency_key="review:story-1",
        )
    )

    captured_request = CapturingHandler.captured_request
    assert response_text == "reviewed"
    assert captured_request.idempotency_key == "review:story-1"
    assert captured_request.body is not None
    assert captured_request.body["structured_output"] == {"schema": structured_output.schema}
    assert_python_v2_request_conforms_to_openapi(captured_request)


@pytest.mark.parametrize(
    ("config_kwargs", "expected_error"),
    [
        ({"base_url": "", "secret": "sekret"}, "missing base_url"),
        ({"base_url": "ftp://example.test", "secret": "sekret"}, "base_url must use http or https"),
        ({"base_url": "http://", "secret": "sekret"}, "base_url must include host"),
        ({"base_url": "http://example.test", "secret": ""}, "missing secret"),
        (
            {"base_url": "http://example.test", "secret": "sekret", "model_profile_path": "/profiles/user.json"},
            "model_profile_path requires model_profile_reader",
        ),
        (
            {
                "base_url": "http://example.test",
                "secret": "sekret",
                "model_profile_reader": read_model_profile,
            },
            "model_profile_reader requires model_profile_path",
        ),
        (
            {
                "base_url": "http://example.test",
                "secret": "sekret",
                "model_profile_path": "/profiles/user.json",
                "model_profile_reader": "not-a-reader",
            },
            "model_profile_reader must be callable",
        ),
        (
            {
                "base_url": "http://example.test",
                "secret": "sekret",
                "provider": "gemini",
                "model_profile_path": "/profiles/user.json",
                "model_profile_reader": read_model_profile,
            },
            "model_profile_path conflicts with provider",
        ),
        (
            {
                "base_url": "http://example.test?provider=gemini",
                "secret": "sekret",
                "model_profile_path": "/profiles/user.json",
                "model_profile_reader": read_model_profile,
            },
            "base_url provider query",
        ),
        (
            {
                "base_url": "http://example.test?model=gpt-5-mini",
                "secret": "sekret",
                "model_profile_path": "/profiles/user.json",
                "model_profile_reader": read_model_profile,
            },
            "base_url model query",
        ),
    ],
)
def test_config_validation_errors(config_kwargs: dict[str, object], expected_error: str) -> None:
    """Invalid config fails at the package boundary."""

    with pytest.raises(LLMProxyClientError, match=expected_error):
        ClientConfig(**config_kwargs)


@pytest.mark.parametrize(
    ("request_kwargs", "expected_error"),
    [
        ({"messages": ()}, "missing messages"),
        (
            {
                "messages": (
                    ClientMessage(role="user", content="prompt", order=1),
                    ClientMessage(role="assistant", content="answer"),
                ),
            },
            "all messages must include order",
        ),
        (
            {
                "messages": (
                    ClientMessage(role="user", content="prompt", order=1),
                    ClientMessage(role="assistant", content="answer", order=1),
                ),
            },
            "duplicate message order",
        ),
        (
            {"messages": (ClientMessage(role="user", content="prompt"),), "max_tokens": 0},
            "max_tokens must be positive",
        ),
        (
            {"messages": (ClientMessage(role="user", content="prompt"),), "reasoning_effort": ""},
            "reasoning_effort must be nonblank",
        ),
        (
            {"messages": (ClientMessage(role="user", content="prompt"),), "web_search": "true"},
            "web_search must be a boolean",
        ),
        (
            {"messages": (ClientMessage(role="user", content="prompt"),), "web_search": 1},
            "web_search must be a boolean",
        ),
        (
            {"messages": (ClientMessage(role="user", content="prompt"),), "store": "false"},
            "store must be a boolean",
        ),
        (
            {"messages": (ClientMessage(role="user", content="prompt"),), "request_timeout_seconds": 0},
            "request_timeout_seconds must be a positive whole number",
        ),
        (
            {"messages": (ClientMessage(role="user", content="prompt"),), "request_timeout_seconds": 1.5},
            "request_timeout_seconds must be a positive whole number",
        ),
        (
            {"messages": (ClientMessage(role="user", content="prompt"),), "request_timeout_seconds": True},
            "request_timeout_seconds must be a positive whole number",
        ),
        (
            {"messages": (ClientMessage(role="user", content="prompt"),), "structured_output": "invalid"},
            "invalid structured output",
        ),
        (
            {"messages": (ClientMessage(role="user", content="prompt"),), "execution_mode": "auto"},
            "execution_mode",
        ),
        (
            {"messages": (ClientMessage(role="user", content="prompt"),), "respond_async": "true"},
            "respond_async must be a boolean",
        ),
        (
            {"messages": (ClientMessage(role="user", content="prompt"),), "respond_async": True},
            "respond-async requires structured_output",
        ),
        (
            {
                "messages": (ClientMessage(role="user", content="prompt"),),
                "structured_output": ClientStructuredOutput(schema={"type": "object"}),
                "idempotency_key": "request-1",
                "request_timeout_seconds": 10,
                "respond_async": True,
            },
            "respond-async requires structured_output and an omitted request timeout",
        ),
        (
            {
                "messages": (ClientMessage(role="user", content="prompt"),),
                "web_search": True,
                "structured_output": ClientStructuredOutput(schema={}),
                "idempotency_key": "request-1",
            },
            "structured output conflicts with web_search",
        ),
    ],
)
def test_messages_request_validation_errors(request_kwargs: dict[str, object], expected_error: str) -> None:
    """Invalid v2 request input fails at the package boundary."""

    with pytest.raises(LLMProxyClientError, match=expected_error):
        ClientMessagesRequest(**request_kwargs)


@pytest.mark.parametrize(
    ("schema", "expected_error"),
    [
        ([], "schema must be an object"),
        ({"const": float("nan")}, "schema must be valid JSON"),
    ],
)
def test_structured_output_validation_errors(
    schema: object, expected_error: str
) -> None:
    """Invalid structured-output input fails before HTTP work."""

    with pytest.raises(LLMProxyClientError, match=expected_error):
        ClientStructuredOutput(schema=schema)  # type: ignore[arg-type]


@pytest.mark.parametrize(
    ("message_kwargs", "expected_error"),
    [
        ({"role": "function", "content": "tool result"}, "unsupported message role"),
        ({"role": "user", "content": ""}, "empty message content"),
        ({"role": "user", "content": "prompt", "order": -1}, "message order must be non-negative"),
    ],
)
def test_message_validation_errors(message_kwargs: dict[str, object], expected_error: str) -> None:
    """Invalid message input fails at the package boundary."""

    with pytest.raises(LLMProxyClientError, match=expected_error):
        ClientMessage(**message_kwargs)


def test_http_error_exposes_status_and_body(running_server: RunningServer) -> None:
    """Non-success HTTP responses are typed errors with status and body."""

    CapturingHandler.response_status = 502
    CapturingHandler.response_body = "upstream failed"
    client = Client(
        ClientConfig(
            base_url=f"{running_server.url}/?provider=gemini",
            secret="test-secret",
        )
    )

    with pytest.raises(LLMProxyHTTPError) as error_info:
        client.post_messages(
            ClientMessagesRequest(
                messages=(ClientMessage(role="user", content="prompt"),),
                model="gpt-5-mini",
                request_timeout_seconds=12,
            )
        )

    assert error_info.value.status_code == 502
    assert error_info.value.body == "upstream failed"
    assert error_info.value.request_context == "provider=gemini model=gpt-5-mini request_timeout_seconds=12"
    assert "provider=gemini model=gpt-5-mini request_timeout_seconds=12" in str(error_info.value)


def test_transport_error_is_typed() -> None:
    """Transport errors are surfaced separately from HTTP status errors."""

    def failing_opener(request: urllib.request.Request, *, timeout: float | None = None) -> ClientHTTPResponse:
        raise urllib.error.URLError("network unavailable")

    client = Client(
        ClientConfig(
            base_url="http://example.test/?provider=gemini",
            secret="test-secret",
        ),
        opener=failing_opener,
    )

    with pytest.raises(
        LLMProxyTransportError,
        match="provider=gemini model=gpt-5-mini request_timeout_seconds=9.*network unavailable",
    ):
        client.post_messages(
            ClientMessagesRequest(
                messages=(ClientMessage(role="user", content="prompt"),),
                model="gpt-5-mini",
                request_timeout_seconds=9,
            )
        )


def test_transport_owned_timeout_is_typed_transport_error() -> None:
    """An injected transport may still enforce its independently owned cancellation policy."""

    def timing_out_opener(request: urllib.request.Request, *, timeout: float | None = None) -> ClientHTTPResponse:
        raise TimeoutError("transport timed out")

    client = Client(
        ClientConfig(base_url="http://example.test", secret="test-secret"),
        opener=timing_out_opener,
    )

    with pytest.raises(
        LLMProxyTransportError,
        match="provider=omitted model=omitted request_timeout_seconds=omitted.*transport timed out",
    ):
        client.post_messages(ClientMessagesRequest(messages=(ClientMessage(role="user", content="prompt"),)))


def test_ssl_failure_is_typed_transport_error() -> None:
    """Raw socket and SSL style failures are surfaced through the transport-error contract."""

    def failing_opener(request: urllib.request.Request, *, timeout: float | None = None) -> ClientHTTPResponse:
        raise OSError("record layer failure")

    client = Client(
        ClientConfig(
            base_url="http://example.test/?provider=openai",
            secret="test-secret",
        ),
        opener=failing_opener,
    )

    with pytest.raises(
        LLMProxyTransportError,
        match="provider=openai model=gpt-5.5 request_timeout_seconds=240.*record layer failure",
    ):
        client.post_messages(
            ClientMessagesRequest(
                messages=(ClientMessage(role="user", content="prompt"),),
                model="gpt-5.5",
                request_timeout_seconds=240,
            )
        )


@pytest.mark.parametrize("stall", ["headers", "body", "poll_interval"])
def test_media_wait_bounds_status_requests_by_deadline(stall: str) -> None:
    operation = {
        "operation_id": "mop_0123456789abcdef0123456789abcdef",
        "capability": "audio.transcribe", "provider": "dictator", "model": "dictator-speech-v1",
        "catalog_revision": "revision", "state": "queued", "cancellation_state": "not_requested",
        "outputs": [], "cost": {"available": False, "reason": "exact_price_unavailable"},
        "accepted_at": "2026-09-10T20:00:00Z", "updated_at": "2026-09-10T20:00:00Z",
        "deadline_at": "2026-09-10T20:15:00Z",
    }
    requests: list[str] = []
    release = threading.Event()

    class StatusHandler(BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            requests.append(self.path)
            body = json.dumps(operation).encode()
            if stall == "headers":
                release.wait(0.8)
            self.send_response(200)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            if stall == "body":
                self.wfile.flush()
                release.wait(0.8)
            try:
                self.wfile.write(body)
            except BrokenPipeError:
                pass  # The wait deadline closes the client connection.

    server = ThreadingHTTPServer(("127.0.0.1", 0), StatusHandler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    client = Client(ClientConfig(base_url=f"http://127.0.0.1:{server.server_port}", secret="wait-secret"))
    started = time.monotonic()
    try:
        with pytest.raises(LLMProxyTransportError):
            client.wait_media_operation(operation["operation_id"], poll_interval_seconds=1, timeout_seconds=0.1)
        elapsed = time.monotonic() - started
        assert elapsed < 0.5, f"wait exceeded deadline: {elapsed:.3f}s"
        assert len(requests) == 1, f"poll started after deadline: {len(requests)} requests"
    finally:
        release.set()
        server.shutdown()
        server.server_close()
        thread.join()


def test_aspect_ratio_image_uses_canonical_operation_over_http() -> None:
    """Typed image controls use the shared operation endpoint and tenant credential."""

    captured: list[dict[str, Any]] = []

    class Handler(BaseHTTPRequestHandler):
        def do_POST(self) -> None:
            assert self.path == "/model/v1/operations"
            assert self.headers["Authorization"] == "Bearer tenant-key"
            assert self.headers["Idempotency-Key"] == "image-one"
            payload = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
            captured.append(payload)
            response = {
                "operation_id": "mop_0123456789abcdef0123456789abcdef",
                "capability": "image.generate",
                "provider": payload["provider"],
                "model": payload["model"],
                "catalog_revision": "sha256-revision",
                "state": "queued",
                "cancellation_state": "not_requested",
                "outputs": [],
                "cost": {"available": False, "reason": "exact_price_unavailable"},
                "accepted_at": "2026-09-20T00:00:00Z",
                "updated_at": "2026-09-20T00:00:00Z",
                "deadline_at": "2026-09-20T00:15:00Z",
            }
            self.send_response(202)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(json.dumps(response).encode())

        def log_message(self, format: str, *args: Any) -> None:
            pass

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    thread = threading.Thread(target=server.serve_forever)
    thread.start()
    try:
        client = Client(ClientConfig(base_url=f"http://127.0.0.1:{server.server_port}", secret="tenant-key"))
        image = ClientAspectRatioImageInput("fal", "reve-2.1", "A lighthouse", "1:1", "png", 2)
        operation = client.create_media_operation("image-one", image.operation())
        assert operation.provider == "fal"
        assert captured == [{
            "capability": "image.generate", "provider": "fal", "model": "reve-2.1",
            "input": {"prompt": "A lighthouse"},
            "controls": {"aspect_ratio": "1:1", "output_format": "png", "output_count": 2},
        }]
    finally:
        server.shutdown()
        server.server_close()
        thread.join()


def test_elevenlabs_account_resources_use_typed_http_contract() -> None:
    model = {"model_id": "eleven_v3", "name": "Eleven v3", "can_do_text_to_speech": True, "can_do_voice_conversion": False,
             "maximum_text_length_per_request": 5000, "max_characters_request_free_user": None, "max_characters_request_subscribed_user": 5000}
    subscription = {"tier": "creator", "status": "active", "character_count": 100, "character_limit": 10000,
                    "credit_extension": {"unlimited": True, "value": None}, "can_extend_credit_limit": True,
                    "current_overage": {"amount": "1.25", "currency": "usd"}, "has_open_invoices": False,
                    "currency": "usd", "next_character_count_reset_unix": 1790000000}
    payload: dict[str, Any] = {"provider": "elevenlabs", "models": [model]}

    class Handler(BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            assert self.headers.get("Authorization") == "Bearer tenant-secret"
            assert self.path in {"/model/v1/provider-resources/elevenlabs/metadata", "/model/v1/provider-resources/elevenlabs/quotas"}
            body = json.dumps(payload).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, format: str, *args: Any) -> None:
            pass

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    worker = threading.Thread(target=server.serve_forever, daemon=True)
    worker.start()
    try:
        client = Client(ClientConfig(base_url=f"http://127.0.0.1:{server.server_port}/v2", secret="tenant-secret"))
        result = client.get_provider_metadata("elevenlabs")
        assert result.models[0].model_id == "eleven_v3"
        assert result.models[0].maximum_text_length_per_request == 5000
        payload = {"provider": "elevenlabs", "subscription": subscription}
        quota = client.get_provider_quotas("elevenlabs")
        assert quota.subscription.credit_extension.unlimited
        assert quota.subscription.current_overage is not None
        assert quota.subscription.current_overage.amount == "1.25"
        for invalid in ({}, {"provider": "other", "subscription": subscription}, {"provider": "elevenlabs", "subscription": {}}):
            payload = invalid
            with pytest.raises(LLMProxyTransportError):
                client.get_provider_quotas("elevenlabs")
        subscription["credit_extension"] = {"unlimited": False, "value": 0}
        subscription["current_overage"] = None
        payload = {"provider": "elevenlabs", "subscription": subscription}
        assert client.get_provider_quotas("elevenlabs").subscription.credit_extension.value == 0
        subscription["credit_extension"] = {"unlimited": True, "value": 1}
        with pytest.raises(LLMProxyTransportError):
            client.get_provider_quotas("elevenlabs")
        for invalid in ({}, {"provider": "elevenlabs", "models": [{}]}, {"provider": "elevenlabs", "models": [model, model]}):
            payload = invalid
            with pytest.raises(LLMProxyTransportError):
                client.get_provider_metadata("elevenlabs")
        for provider in ("", "ElevenLabs", "elevenlabs/other"):
            with pytest.raises(LLMProxyClientError):
                client.get_provider_metadata(provider)
            with pytest.raises(LLMProxyClientError):
                client.get_provider_quotas(provider)
    finally:
        server.shutdown()
        server.server_close()
        worker.join()


@pytest.mark.parametrize("capability", ["audio.align", "audio.dictionary.create", "video.lipsync", "video.translate", "avatar.create", "avatar.video.generate"])
def test_client_model_free_alignment_uses_exact_service_contract(capability: str) -> None:
    """One provider service omits the model in requests and responses."""

    service = {"capability": capability, "provider": "elevenlabs", "controls": [], "limits": []}
    operation = {
        "operation_id": "mop_0123456789abcdef0123456789abcdef",
        "capability": capability, "provider": "elevenlabs", "catalog_revision": "current",
        "state": "succeeded", "cancellation_state": "not_requested", "outputs": [],
        "cost": {"available": False, "reason": "exact_price_unavailable"},
        "accepted_at": "2026-09-20T10:00:00Z", "updated_at": "2026-09-20T10:01:00Z",
        "deadline_at": "2026-09-20T10:15:00Z",
    }
    discovery = {"catalog_revision": "current", "routes": [], "resources": [], "services": [service]}

    class Handler(BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            data = json.dumps(discovery).encode()
            self.send_response(200)
            self.end_headers()
            self.wfile.write(data)

        def do_POST(self) -> None:
            body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
            assert "model" not in body
            self.send_response(202)
            self.end_headers()
            self.wfile.write(json.dumps(operation).encode())

        def log_message(self, format: str, *args: Any) -> None:
            pass

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    worker = threading.Thread(target=server.serve_forever, daemon=True)
    worker.start()
    try:
        client = Client(ClientConfig(base_url=f"http://127.0.0.1:{server.server_port}", secret="tenant"))
        intent = ClientMediaOperationInput(capability=capability, provider="elevenlabs", model=None, input={}, controls={})
        assert client.get_media_capabilities().services[0].provider == "elevenlabs"
        assert client.create_media_operation("alignment", intent).model is None
        for services in (None, [service, service], [{**service, "model": "fake"}], [{**service, "provider": ""}], [{**service, "capability": "future"}]):
            discovery["services"] = services
            with pytest.raises(LLMProxyTransportError):
                client.get_media_capabilities()
        for model in (None, "", " ", 3):
            operation["model"] = model
            with pytest.raises(LLMProxyTransportError):
                client.create_media_operation("alignment", intent)
    finally:
        server.shutdown()
        server.server_close()
        worker.join()
