"""Optional Python host adapter using PAL's environment and JSON model catalog.

Run with --startup-only to validate configuration without making a request.
Python 3.10 hosts can load this module with the integration disabled.
"""

from __future__ import annotations

import argparse
from dataclasses import asdict, dataclass
import json
import os
from pathlib import Path
from typing import Any, Mapping, TYPE_CHECKING

if TYPE_CHECKING:
    from llm_proxy_client import Client


MODELS_PATH = "LLM_PROXY_MODELS_CONFIG_PATH"
REQUEST_BUDGET = "LLM_PROXY_REQUEST_TIMEOUT_SECONDS"


@dataclass(frozen=True)
class Plugin:
    """Host-owned model aliases and metadata surrounding the official transport."""

    client: Client
    budget: int
    models: Mapping[str, Mapping[str, Any]]
    allowed: frozenset[str]

    def complete(
        self, prompt: str, model: str | None, max_tokens: int | None,
        reasoning_effort: str | None,
    ) -> dict[str, Any]:
        from llm_proxy_client import ClientMessage, ClientMessagesRequest

        selected: Mapping[str, Any] = {}
        if model is not None:
            if model not in self.models:
                raise ValueError("select a model or alias from the host JSON catalog")
            selected = self.models[model]
        if self.allowed and selected.get("model_name") not in self.allowed:
            raise ValueError("select a model permitted by LLM_PROXY_ALLOWED_MODELS")
        result = self.client.post_messages_completion(ClientMessagesRequest(
            messages=(ClientMessage(role="user", content=prompt),),
            model=selected.get("model_name", ""),
            max_tokens=max_tokens if max_tokens is not None else selected.get("max_output_tokens") or None,
            reasoning_effort=reasoning_effort if reasoning_effort is not None else selected.get("default_reasoning_effort"),
            request_timeout_seconds=self.budget,
        ))
        return asdict(result)


def load_plugin(environment: Mapping[str, str]) -> Plugin | None:
    """Enable only when PAL's LLM Proxy API key is set; keep the SDK import optional."""
    secret = environment.get("LLM_PROXY_API_KEY", "").strip()
    if not secret:
        return None
    try:
        from llm_proxy_client import Client, ClientConfig
    except ImportError as error:
        raise ValueError("install llm-proxy-client in this host's Python 3.11+ environment") from error
    try:
        budget = int(environment.get(REQUEST_BUDGET, ""))
    except ValueError as error:
        raise ValueError(f"{REQUEST_BUDGET} must be a positive integer") from error
    if budget <= 0:
        raise ValueError(f"{REQUEST_BUDGET} must be a positive integer")
    client = Client(ClientConfig(
        base_url=environment.get("LLM_PROXY_BASE_URL", ""), secret=secret,
        provider=environment.get("LLM_PROXY_PROVIDER", ""),
    ))
    path = Path(environment.get(MODELS_PATH, "conf/llm_proxy_models.json"))
    try:
        document = json.loads(path.read_text())
    except (OSError, json.JSONDecodeError) as error:
        raise ValueError(f"{MODELS_PATH} must identify a readable JSON model catalog") from error
    if not isinstance(document, dict) or not isinstance(document.get("models"), list) or not document["models"]:
        raise ValueError(f"{MODELS_PATH} must contain a nonempty models array")
    models: dict[str, Mapping[str, Any]] = {}
    for record in document["models"]:
        if not isinstance(record, dict) or not isinstance(record.get("model_name"), str) or not record["model_name"].strip():
            raise ValueError(f"{MODELS_PATH} models require model_name")
        aliases = record.get("aliases", [])
        if not isinstance(aliases, list) or any(not isinstance(alias, str) or not alias.strip() for alias in aliases):
            raise ValueError(f"{MODELS_PATH} model aliases must be nonempty strings")
        if "max_output_tokens" in record and (type(record["max_output_tokens"]) is not int or record["max_output_tokens"] < 0):
            raise ValueError(f"{MODELS_PATH} max_output_tokens must be a nonnegative integer")
        if "default_reasoning_effort" in record and (not isinstance(record["default_reasoning_effort"], str) or not record["default_reasoning_effort"].strip()):
            raise ValueError(f"{MODELS_PATH} default_reasoning_effort must be a nonempty string")
        for name in [record["model_name"], *aliases]:
            if name in models:
                raise ValueError(f"{MODELS_PATH} contains duplicate models or aliases")
            models[name] = record
    configured_allowed = frozenset(name.strip() for name in environment.get("LLM_PROXY_ALLOWED_MODELS", "").split(",") if name.strip())
    if configured_allowed.difference(models):
        raise ValueError("LLM_PROXY_ALLOWED_MODELS must name configured models or aliases")
    allowed = frozenset(models[name]["model_name"] for name in configured_allowed)
    return Plugin(client, budget, models, allowed)


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--startup-only", action="store_true")
    parser.add_argument("--model", help="Host JSON model name or alias; omit for tenant defaults")
    parser.add_argument("--max-tokens", type=int)
    parser.add_argument("--reasoning-effort")
    parser.add_argument("--prompt", default="Reply with Hello.")
    options = parser.parse_args()
    try:
        plugin = load_plugin(os.environ)
        result = {"enabled": plugin is not None}
        if plugin is not None and not options.startup_only:
            result = plugin.complete(options.prompt, options.model, options.max_tokens, options.reasoning_effort)
    except (ValueError, RuntimeError) as error:
        parser.exit(2, f"LLM Proxy plugin: {error}\n")
    print(json.dumps(result))


if __name__ == "__main__":
    main()
