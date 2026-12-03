"""Schema-bound application operations with byte-preserving HTTP transport."""

from __future__ import annotations

import http.client
import json
import math
import re
import secrets
import time
import urllib.error
import urllib.parse
import urllib.request
from dataclasses import dataclass, field
from importlib.resources import files
from types import MappingProxyType
from typing import TYPE_CHECKING, Any, Mapping, Protocol, cast

from ._sdk_operations import Operation
from .completion import CompletionMetadata, completion_from_headers
from .client import ASSET_ID_PATTERN, ASSET_MIME_TYPES, ClientAsset, JSONValue, LLMProxyClientError, LLMProxyTransportError, _asset_timestamp

if TYPE_CHECKING:
    from .client import Client

_PROFILE_RESOURCE = files(__package__).joinpath("_sdk_profile.json")
_PROFILE: dict[str, Any] = json.loads(_PROFILE_RESOURCE.read_text(encoding="utf-8"))
_HEADER_NAME = re.compile(r"^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")
_RESERVED_HEADERS = frozenset({"authorization", "proxy-authorization", "cookie", "host", "content-length", "transfer-encoding"})


def application_contract() -> Mapping[str, JSONValue]:
    """Return the generated OpenAPI operation and schema profile."""
    return cast(dict[str, JSONValue], json.loads(_PROFILE_RESOURCE.read_text(encoding="utf-8")))


@dataclass(frozen=True)
class MultipartPart:
    """One named form part with an optional file name and content type."""

    name: str
    data: bytes
    filename: str | None = None
    content_type: str | None = None

    def __post_init__(self) -> None:
        for value in (self.name, self.filename, self.content_type):
            if value is not None and (not isinstance(value, str) or any(character in value for character in '\r\n"')):
                raise LLMProxyClientError("sdk_multipart_part_invalid")
        if not self.name or not isinstance(self.data, bytes):
            raise LLMProxyClientError("sdk_multipart_part_invalid")


@dataclass(frozen=True)
class SDKRequest:
    """Operation input with exact path, query, header, and body values."""

    path: Mapping[str, str] = field(default_factory=dict)
    query: Mapping[str, str] = field(default_factory=dict)
    headers: Mapping[str, str] = field(default_factory=dict)
    body: bytes | None = field(default=None, repr=False)
    content_type: str = ""
    timeout_seconds: float | None = None

    def __post_init__(self) -> None:
        for name in ("path", "query", "headers"):
            values = getattr(self, name)
            if not isinstance(values, Mapping) or any(not isinstance(key, str) or not isinstance(value, str) for key, value in values.items()):
                raise LLMProxyClientError(f"sdk_request_{name}_invalid")
            object.__setattr__(self, name, MappingProxyType(dict(values)))
        if self.body is not None and not isinstance(self.body, bytes):
            raise LLMProxyClientError("sdk_request_body_invalid")
        if not isinstance(self.content_type, str) or "\r" in self.content_type or "\n" in self.content_type:
            raise LLMProxyClientError("sdk_request_content_type_invalid")
        if self.timeout_seconds is not None and (isinstance(self.timeout_seconds, bool) or not isinstance(self.timeout_seconds, (int, float)) or not math.isfinite(self.timeout_seconds) or self.timeout_seconds <= 0):
            raise LLMProxyClientError("sdk_request_timeout_invalid")

    @classmethod
    def json(
        cls, value: JSONValue, *, path: Mapping[str, str] | None = None,
        query: Mapping[str, str] | None = None, headers: Mapping[str, str] | None = None,
        timeout_seconds: float | None = None,
    ) -> SDKRequest:
        """Encode JSON once while preserving explicit null, false, and zero."""
        try:
            body = json.dumps(value, ensure_ascii=False, allow_nan=False, separators=(",", ":")).encode("utf-8")
        except (TypeError, ValueError, UnicodeError):
            raise LLMProxyClientError("sdk_request_json_invalid") from None
        return cls(path=path or {}, query=query or {}, headers=headers or {}, body=body, content_type="application/json", timeout_seconds=timeout_seconds)

    @classmethod
    def multipart(
        cls, parts: tuple[MultipartPart, ...], *, path: Mapping[str, str] | None = None,
        query: Mapping[str, str] | None = None, headers: Mapping[str, str] | None = None,
        timeout_seconds: float | None = None,
    ) -> SDKRequest:
        """Encode ordered multipart form parts with unchanged file bytes."""
        if not parts or any(not isinstance(part, MultipartPart) for part in parts):
            raise LLMProxyClientError("sdk_multipart_parts_invalid")
        boundary = "llmproxy-" + secrets.token_hex(24)
        chunks: list[bytes] = []
        for part in parts:
            disposition = f'Content-Disposition: form-data; name="{part.name}"'
            if part.filename is not None:
                disposition += f'; filename="{part.filename}"'
            chunks.extend([f"--{boundary}\r\n{disposition}\r\n".encode("utf-8")])
            if part.content_type:
                chunks.append(f"Content-Type: {part.content_type}\r\n".encode("ascii"))
            chunks.extend([b"\r\n", part.data, b"\r\n"])
        chunks.append(f"--{boundary}--\r\n".encode("ascii"))
        return cls(path=path or {}, query=query or {}, headers=headers or {}, body=b"".join(chunks), content_type=f"multipart/form-data; boundary={boundary}", timeout_seconds=timeout_seconds)


@dataclass(frozen=True)
class SDKResponse:
    """One exact HTTP outcome with normalized headers and original bytes."""

    status_code: int
    body: bytes = field(repr=False)
    headers: Mapping[str, str] = field(default_factory=dict)

    def __post_init__(self) -> None:
        if type(self.status_code) is not int or not 100 <= self.status_code <= 599 or not isinstance(self.body, bytes):
            raise LLMProxyTransportError("sdk_response_invalid")
        if not isinstance(self.headers, Mapping) or any(not isinstance(key, str) or not isinstance(value, str) for key, value in self.headers.items()):
            raise LLMProxyTransportError("sdk_response_headers_invalid")
        object.__setattr__(self, "headers", MappingProxyType({name.lower(): value for name, value in self.headers.items()}))

    @property
    def pending(self) -> bool:
        """Whether the server accepted work and returned HTTP 202."""
        return self.status_code == 202

    @property
    def retry_after(self) -> str | None:
        """The original Retry-After value when the response provides one."""
        return self.headers.get("retry-after")

    @property
    def completion(self) -> CompletionMetadata | None:
        """The authoritative native text completion metadata when present."""
        return completion_from_headers(self.headers)

    def text(self) -> str:
        """Decode a text representation as UTF-8."""
        try:
            return self.body.decode("utf-8")
        except UnicodeDecodeError:
            raise LLMProxyTransportError("sdk_response_text_invalid") from None

    def json(self) -> JSONValue:
        """Decode the JSON representation without changing integer precision."""
        try:
            return cast(JSONValue, json.loads(self.body))
        except (json.JSONDecodeError, UnicodeDecodeError):
            raise LLMProxyTransportError("sdk_response_json_invalid") from None


class SDKHTTPError(RuntimeError):
    """An unsuccessful HTTP outcome with an explicitly readable response."""

    def __init__(self, operation: Operation, response: SDKResponse) -> None:
        self.operation = operation
        self.response = response
        self.status_code = response.status_code
        self.proxy_error_code: str | None = None
        try:
            value = response.json()
            error = value.get("error") if isinstance(value, dict) else None
            if isinstance(error, dict):
                code = error.get("code")
                if isinstance(code, str):
                    self.proxy_error_code = code
        except LLMProxyTransportError:
            pass
        super().__init__(f"sdk_http_failure: operation={operation.value} status={response.status_code}")


class SDKTransport(Protocol):
    """A byte-preserving injected HTTP boundary."""

    def __call__(self, request: urllib.request.Request, *, timeout: float | None = None) -> SDKResponse:
        """Execute once and return the exact response, including errors."""


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(
        self, req: urllib.request.Request, fp: Any, code: int, msg: str,
        headers: Any, newurl: str,
    ) -> None:
        return None


def default_sdk_transport(request: urllib.request.Request, *, timeout: float | None = None) -> SDKResponse:
    """Execute one request while retaining all bodies and blocking redirects."""
    deadline = time.monotonic() + timeout if timeout is not None else None
    opener = urllib.request.build_opener(_NoRedirect())
    try:
        response = opener.open(request, timeout=timeout)
    except urllib.error.HTTPError as error:
        response = error
    except (urllib.error.URLError, TimeoutError, OSError, http.client.HTTPException, UnicodeError):
        raise LLMProxyTransportError("sdk_transport_failure") from None
    try:
        with response:
            if deadline is None:
                body = response.read()
            else:
                chunks: list[bytes] = []
                while time.monotonic() < deadline:
                    chunk = response.read1(64 * 1024)
                    if not chunk:
                        break
                    chunks.append(chunk)
                if time.monotonic() >= deadline:
                    raise TimeoutError("SDK response exceeded its transport budget")
                body = b"".join(chunks)
                remaining = response.headers.get("Content-Length", "")
                if request.get_method() != "HEAD" and response.status not in (204, 304) and remaining.isascii() and remaining.isdecimal() and len(body) != int(remaining):
                    raise http.client.IncompleteRead(b"")
            return SDKResponse(response.status, body, dict(response.headers.items()))
    except (TimeoutError, OSError, http.client.HTTPException):
        raise LLMProxyTransportError("sdk_response_read_failure") from None


def _parameters(
    supplied: Mapping[str, str], metadata: list[dict[str, Any]], location: str,
) -> dict[str, str]:
    allowed = {str(parameter["name"]): parameter["required"] for parameter in metadata}
    if set(supplied) - set(allowed) or any(required and name not in supplied for name, required in allowed.items()):
        raise LLMProxyClientError(f"sdk_request_{location}_invalid")
    if any("\r" in value or "\n" in value for value in supplied.values()):
        raise LLMProxyClientError(f"sdk_request_{location}_invalid")
    return dict(supplied)


def call(client: Client, operation: Operation, request: SDKRequest) -> SDKResponse:
    """Execute one operation from the package's generated contract."""
    if not isinstance(operation, Operation) or not isinstance(request, SDKRequest):
        raise LLMProxyClientError("sdk_operation_or_request_invalid")
    metadata = cast(dict[str, Any], _PROFILE["operations"][operation.value])
    path_values = _parameters(request.path, metadata["pathParameters"], "path")
    query = _parameters(request.query, metadata["queryParameters"], "query")
    header_parameters = cast(list[dict[str, Any]], metadata["requestHeaders"])
    header_names = {str(parameter["name"]).lower(): parameter for parameter in header_parameters}
    headers: dict[str, str] = {}
    for name, value in request.headers.items():
        lower = name.lower()
        if not _HEADER_NAME.fullmatch(name) or lower in _RESERVED_HEADERS or lower not in header_names or "\r" in value or "\n" in value or lower in headers:
            raise LLMProxyClientError("sdk_request_header_invalid")
        headers[lower] = value
    if any(parameter["required"] and str(parameter["name"]).lower() not in headers for parameter in header_parameters):
        raise LLMProxyClientError("sdk_request_header_missing")
    path = str(metadata["path"])
    for name, value in path_values.items():
        path = path.replace("{" + name + "}", urllib.parse.quote(value, safe=""))
    body_metadata = metadata["request"]
    if body_metadata is None:
        if request.body is not None or request.content_type:
            raise LLMProxyClientError("sdk_request_body_forbidden")
    else:
        if body_metadata["required"] and request.body is None:
            raise LLMProxyClientError("sdk_request_body_required")
        if request.body is not None:
            media_type = request.content_type.split(";", 1)[0].strip().lower()
            if media_type not in body_metadata["contentTypes"]:
                raise LLMProxyClientError("sdk_request_content_type_unsupported")
            headers["content-type"] = request.content_type
    base = urllib.parse.urlsplit(client.config.base_url.strip())
    if base.username is not None or base.password is not None or base.fragment:
        raise LLMProxyClientError("sdk_config_origin_invalid")
    if any(character in client.config.secret for character in "\r\n"):
        raise LLMProxyClientError("sdk_config_credential_invalid")
    if "provider" in {parameter["name"] for parameter in metadata["queryParameters"]} and "provider" not in query:
        configured_provider = client.config.provider.strip()
        if not configured_provider:
            configured_provider = dict(urllib.parse.parse_qsl(base.query)).get("provider", "")
        if configured_provider:
            query["provider"] = configured_provider
    prefix = base.path.rstrip("/")
    if prefix.endswith("/v2"):
        prefix = prefix[:-3]
    authentication = metadata["authentication"]
    if authentication == "bearer":
        headers["authorization"] = f"Bearer {client.config.secret.strip()}"
    address = urllib.parse.urlunsplit((base.scheme, base.netloc, prefix + path, urllib.parse.urlencode(query), ""))
    prepared = urllib.request.Request(address, data=request.body, headers=headers, method=metadata["method"])
    try:
        response = (client.sdk_transport or default_sdk_transport)(prepared, timeout=request.timeout_seconds)
    except (urllib.error.URLError, TimeoutError, OSError, http.client.HTTPException, UnicodeError):
        raise LLMProxyTransportError(f"sdk_transport_failure: operation={operation.value}") from None
    if not isinstance(response, SDKResponse):
        raise LLMProxyTransportError("sdk_transport_response_invalid")
    if not 200 <= response.status_code < 300:
        raise SDKHTTPError(operation, response)
    return response


def asset(response: SDKResponse) -> ClientAsset:
    """Decode a typed asset metadata response."""
    value = response.json()
    if not isinstance(value, dict) or set(value) != {"asset_id", "mime_type", "size_bytes", "state", "created_at", "expires_at"}:
        raise LLMProxyTransportError("sdk_asset_response_invalid")
    size = value["size_bytes"]
    if type(size) is not int or size <= 0 or not all(isinstance(value[name], str) for name in ("asset_id", "mime_type", "state", "created_at", "expires_at")):
        raise LLMProxyTransportError("sdk_asset_response_invalid")
    if not ASSET_ID_PATTERN.fullmatch(cast(str, value["asset_id"])) or value["mime_type"] not in ASSET_MIME_TYPES or value["state"] != "available":
        raise LLMProxyTransportError("sdk_asset_response_invalid")
    if _asset_timestamp(value["expires_at"]) <= _asset_timestamp(value["created_at"]):
        raise LLMProxyTransportError("sdk_asset_response_invalid")
    return ClientAsset(
        asset_id=cast(str, value["asset_id"]), mime_type=value["mime_type"],
        size_bytes=size, state=value["state"],
        created_at=cast(str, value["created_at"]), expires_at=cast(str, value["expires_at"]),
    )
