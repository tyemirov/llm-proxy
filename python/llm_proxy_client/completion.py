"""Provider-neutral result metadata from canonical native completion headers."""

from __future__ import annotations

from dataclasses import dataclass
from typing import Literal, Mapping


@dataclass(frozen=True)
class CompletionMetadata:
    request_id: str | None
    resolved_provider: str | None
    resolved_model: str | None
    state: Literal["completed"]
    input_tokens: int | None
    output_tokens: int | None
    total_tokens: int | None


@dataclass(frozen=True)
class CompletionResult:
    text: str
    metadata: CompletionMetadata | None


def completion_from_headers(headers: Mapping[str, str]) -> CompletionMetadata | None:
    """Read measured counts without estimating or filling absent values."""
    normalized = {name.lower(): value for name, value in headers.items()}
    if normalized.get("x-llm-proxy-completion-state") != "completed":
        return None

    def count(name: str) -> int | None:
        value = normalized.get(name, "")
        if not value.isascii() or not value.isdecimal() or len(value) > 19:
            return None
        result = int(value)
        return result if result <= 9_223_372_036_854_775_807 else None

    return CompletionMetadata(
        normalized.get("x-llm-proxy-request-id"), normalized.get("x-llm-proxy-resolved-provider"),
        normalized.get("x-llm-proxy-resolved-model"), "completed", count("x-llm-proxy-request-tokens"),
        count("x-llm-proxy-response-tokens"), count("x-llm-proxy-total-tokens"),
    )
