"""Run the installed Python package against the shared conformance server."""

from __future__ import annotations

import argparse
import base64
import json
from threading import Event, Timer
import urllib.error
import urllib.request
from typing import Any

from llm_proxy_client import (
    BufferedEventStream, Client, ClientConfig, MultipartPart, Operation, RecoveryError, RecoveryPolicy,
    RecoveryTarget, SDKHTTPError, TypedOperations, application_contract, recover_status, submit_and_recover_native,
)
from llm_proxy_client.typed_sdk import request_from_input


def control(origin: str, path: str, value: dict[str, Any] | None = None) -> Any:
    data = None if value is None else json.dumps(value).encode("utf-8")
    request = urllib.request.Request(
        origin + "/__sdk_conformance__/" + path, data=data,
        headers={"Content-Type": "application/json"},
        method="GET" if value is None else "POST",
    )
    try:
        with urllib.request.urlopen(request) as response:
            body = response.read()
            return json.loads(body) if body else None
    except urllib.error.HTTPError as error:
        raise AssertionError(f"{path}: {error.read().decode()}") from None


def typed_input(value: dict[str, Any]) -> dict[str, Any]:
    arguments = {
        "path": value.get("path", {}), "query": value.get("query", {}),
        "headers": value.get("headers", {}),
    }
    body = value.get("body")
    if body is None:
        return arguments
    if "json" in body:
        return {**arguments, "body": {"json": body["json"]}}
    if "multipart" in body:
        parts = tuple(
            MultipartPart(
                name=part["name"],
                data=base64.b64decode(part["base64"]) if "base64" in part else part["text"].encode("utf-8"),
                filename=part.get("filename"), content_type=part.get("contentType"),
            )
            for part in body["multipart"]
        )
        return {**arguments, "body": {"multipart": parts}}
    data = base64.b64decode(body["base64"]) if "base64" in body else body["text"].encode("utf-8")
    return {**arguments, "body": {"data": data}, "content_type": value.get("contentType", "")}


def verify_recovery(origin: str, client: Client, scenario: dict[str, Any]) -> None:
    control(origin, "recovery", {"id": scenario["id"]})
    cancellation = Event()
    timer = None
    if "cancelAfterMs" in scenario:
        timer = Timer(scenario["cancelAfterMs"] / 1000, cancellation.set)
        timer.start()
    policy = RecoveryPolicy(scenario["policy"]["maxReads"], scenario["policy"]["timeoutMs"] / 1000)
    outcome = "completed"
    try:
        if "submission" in scenario:
            request = request_from_input(typed_input(scenario["submission"]["request"]))
            observed = submit_and_recover_native(client, request, policy,
                allow_confirmed_retry=scenario.get("allowConfirmedRetry", False), cancellation=cancellation)
        else:
            target = RecoveryTarget(Operation(scenario["operationId"]), scenario["identity"])
            observed = recover_status(client, target, policy, cancellation=cancellation)
    except RecoveryError as error:
        observed = error.observation
        outcome = error.outcome
    finally:
        if timer:
            timer.cancel()
    result = {"id": scenario["id"], "identity": observed.identity, "outcome": outcome}
    if observed.response is not None and observed.observed_operation is not None:
        result.update(status=observed.response.status_code, observedOperation=observed.observed_operation.value)
    control(origin, "recovery-result", result)


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--origin", required=True)
    options = parser.parse_args()
    manifest = control(options.origin, "manifest")
    if manifest["mode"] != "tenant":
        raise ValueError("Python conformance requires the tenant transport")
    contract = application_contract()
    schemas = contract.get("schemas")
    if contract["sha256"] != manifest["sha256"] or not isinstance(schemas, dict) or "MediaOperationRequest" not in schemas:
        raise ValueError("Python package profile mismatch")
    client = Client(ClientConfig(base_url=options.origin, secret=manifest["credential"]))
    for fixture in manifest["cases"]:
        control(options.origin, "case", {"id": fixture["id"]})
        operation = Operation(fixture["operationId"])
        typed = None
        try:
            typed = getattr(TypedOperations, operation.name).call(client, typed_input(fixture["request"]))
            response = typed.response
        except SDKHTTPError as failure:
            response = failure.response
        result: dict[str, Any] = {
            "id": fixture["id"], "operationId": operation.value,
            "status": response.status_code, "headers": dict(response.headers),
        }
        expected = fixture["response"].get("body")
        if expected is not None:
            if "json" in expected:
                result["body"] = {"json": typed.value if typed is not None else response.json()}
            elif "text" in expected:
                result["body"] = {"text": typed.value.text if typed is not None and isinstance(typed.value, BufferedEventStream) else response.text()}
            else:
                result["body"] = {"base64": base64.b64encode(response.body).decode("ascii")}
        elif response.body:
            raise AssertionError(f"Unexpected response body for {fixture['id']}")
        control(options.origin, "result", result)
    for scenario in manifest["recovery"]:
        verify_recovery(options.origin, client, scenario)
    print(json.dumps(control(options.origin, "report")))


if __name__ == "__main__":
    main()
