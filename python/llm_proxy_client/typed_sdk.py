"""Operation-specific typed requests and response representations."""

from __future__ import annotations

from dataclasses import dataclass
from typing import TYPE_CHECKING, Generic, Literal, Mapping, TypedDict, TypeVar, cast

from ._sdk_operations import Operation
from .application_sdk import MultipartPart, SDKRequest, SDKResponse
from .client import JSONValue, LLMProxyClientError

if TYPE_CHECKING:
    from .client import Client

Input = TypeVar("Input")
Result = TypeVar("Result")
Payload = TypeVar("Payload")


class JSONBody(TypedDict, Generic[Payload]):
    """A body encoded from a declared application schema."""

    json: Payload


class BinaryBody(TypedDict):
    """Exact bytes for a media or asset body."""

    data: bytes


class MultipartBody(TypedDict):
    """Ordered text and binary form fields."""

    multipart: tuple[MultipartPart, ...]


@dataclass(frozen=True)
class BufferedEventStream:
    """Specialized representation of a buffered server-sent event result."""

    text: str


@dataclass(frozen=True)
class TypedResult(Generic[Result]):
    """The declared result together with status, response headers, and original bytes."""

    response: SDKResponse
    representation: Literal["json", "pending", "empty", "text", "event_stream", "binary"]
    value: Result

    @property
    def pending(self) -> bool:
        return self.response.pending


def _wire_fields(values: object) -> dict[str, str]:
    if not isinstance(values, Mapping):
        raise LLMProxyClientError("sdk_request_fields_invalid")
    return {
        name: str(value).lower() if isinstance(value, bool) else str(value)
        for name, value in values.items()
    }


def request_from_input(input: Mapping[str, object]) -> SDKRequest:
    """Encode the language-native representation once at the request boundary."""
    path = _wire_fields(input.get("path", {}))
    query = _wire_fields(input.get("query", {}))
    headers = _wire_fields(input.get("headers", {}))
    timeout = cast(float | None, input.get("timeout_seconds"))
    body = cast(Mapping[str, object] | None, input.get("body"))
    if body is None:
        return SDKRequest(path=path, query=query, headers=headers, timeout_seconds=timeout)
    if "json" in body:
        return SDKRequest.json(cast(JSONValue, body["json"]), path=path, query=query, headers=headers, timeout_seconds=timeout)
    if "multipart" in body:
        return SDKRequest.multipart(cast(tuple[MultipartPart, ...], body["multipart"]), path=path, query=query, headers=headers, timeout_seconds=timeout)
    data = cast(bytes, body["data"])
    return SDKRequest(path=path, query=query, headers=headers, body=data, content_type=cast(str, input.get("content_type", "")), timeout_seconds=timeout)


def decode_result(operation: Operation, response: SDKResponse) -> TypedResult[object]:
    """Select the typed result from the server's actual representation."""
    media_type = response.headers.get("content-type", "").split(";", 1)[0].lower()
    if not response.body:
        return TypedResult(response, "empty", None)
    if operation is Operation.DOWNLOAD_TENANT_ASSET:
        return TypedResult(response, "binary", response.body)
    if media_type == "application/json":
        return TypedResult(response, "pending" if response.pending else "json", response.json())
    if media_type == "text/event-stream":
        return TypedResult(response, "event_stream", BufferedEventStream(response.text()))
    if media_type.startswith("text/") or media_type == "application/xml":
        return TypedResult(response, "text", response.text())
    return TypedResult(response, "binary", response.body)


@dataclass(frozen=True)
class TypedOperation(Generic[Input, Result]):
    """Bind a generated input and result to an immutable operation identifier."""

    operation: Operation

    def call(self, client: Client, input: Input) -> TypedResult[Result]:
        values = cast(Mapping[str, object], input)
        request = request_from_input(values)
        if self.operation is Operation.POST_SYSTEM_ONE:
            encoding = next((value for name, value in request.headers.items() if name.lower() == "content-encoding"), "")
            data = cast(Mapping[str, object] | None, values.get("body"))
            if (data is not None and "data" in data) != (encoding in {"gzip", "x-gzip", "zstd"}):
                raise LLMProxyClientError("encoded System One body requires matching Content-Encoding")
        return self.call_wire(client, request)

    def call_wire(self, client: Client, request: SDKRequest) -> TypedResult[Result]:
        """Use exact encoded bytes from a portable request document."""
        return cast(TypedResult[Result], decode_result(self.operation, client.call(self.operation, request)))
