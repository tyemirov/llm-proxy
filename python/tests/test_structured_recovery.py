"""Recovery of a keyed request through the official Python client."""

from __future__ import annotations

import json
import math
import threading
import urllib.request
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any

import pytest

from llm_proxy_client import (
    Client,
    ClientConfig,
    ClientHTTPResponse,
    ClientMessage,
    ClientMessagesRequest,
    ClientStructuredOutput,
    LLMProxyClientError,
    LLMProxyHTTPError,
    LLMProxyRequestPendingError,
    LLMProxyTransportError,
)


class Clock:
    def __init__(self) -> None:
        self.seconds = 0.0
        self.sleeps: list[float] = []

    def sleep(self, seconds: float) -> None:
        self.sleeps.append(seconds)
        self.seconds += seconds


@pytest.fixture
def clock(monkeypatch: pytest.MonkeyPatch) -> Clock:
    value = Clock()
    monkeypatch.setattr("llm_proxy_client.client.time.sleep", value.sleep)
    monkeypatch.setattr("llm_proxy_client.client.time.monotonic", lambda: value.seconds)
    monkeypatch.setattr("llm_proxy_client.client.time.time", lambda: 1796260000.0 + value.seconds)
    return value


def request() -> ClientMessagesRequest:
    return ClientMessagesRequest(
        messages=(ClientMessage(role="user", content="Review this Bulgarian text."),),
        model="model-under-test",
        structured_output=ClientStructuredOutput(schema={"type": "object"}),
        idempotency_key="bulgarian:story:chunk-1",
        request_timeout_seconds=900,
    )


def succeeded() -> ClientHTTPResponse:
    return ClientHTTPResponse(200, '{"ttsText":"Иван."}', {"X-LLM-Proxy-Structured-Request-State": "succeeded"})


def failed(cause: str = "request_timeout", identifier: str = "attempt-1", status: int = 504) -> ClientHTTPResponse:
    return ClientHTTPResponse(status, json.dumps({"error": {
        "code": "structured_request_failed", "state": "failed", "cause": cause,
        "proxy_request_id": identifier,
    }}), {"X-LLM-Proxy-Retry-Allowed": "same-intent"})


def pending(headers: dict[str, str] | None = None) -> ClientHTTPResponse:
    return ClientHTTPResponse(202, json.dumps({
        "state": "dispatched", "proxy_request_id": "attempt-1", "started_at": "2026-12-03T00:00:00Z",
        "updated_at": "2026-12-03T00:00:01Z", "elapsed_seconds": 1,
    }), headers or {})


def scripted(responses: list[ClientHTTPResponse | Exception], retries: int = 3) -> tuple[Client, list[urllib.request.Request]]:
    calls: list[urllib.request.Request] = []

    def opener(outbound: urllib.request.Request, *, timeout: float | None = None) -> ClientHTTPResponse:
        calls.append(outbound)
        outcome = responses.pop(0)
        if isinstance(outcome, Exception):
            raise outcome
        return outcome

    return Client(ClientConfig(base_url="http://localhost", secret="private-key", structured_request_retries=retries), opener), calls


def test_recovers_504_by_reading_saved_answer(clock: Clock) -> None:
    client, calls = scripted([ClientHTTPResponse(504, ""), succeeded()])
    assert client.post_messages(request()) == '{"ttsText":"Иван."}'
    assert [call.method for call in calls] == ["POST", "GET"]
    assert {call.get_header("Idempotency-key") for call in calls} == {request().idempotency_key}


@pytest.mark.parametrize("body", ["", "<html>upstream failure</html>", '{"partial":'])
def test_malformed_successful_post_reconciles_the_original_key(clock: Clock, body: str) -> None:
    client, calls = scripted([ClientHTTPResponse(200, body, {"Retry-After": "23"}), succeeded()])
    assert client.post_messages(request()) == '{"ttsText":"Иван."}'
    assert [call.method for call in calls] == ["POST", "GET"]
    assert {call.get_header("Idempotency-key") for call in calls} == {request().idempotency_key}
    assert clock.sleeps == [23]


def test_malformed_retry_post_reconciles_its_saved_answer(clock: Clock) -> None:
    client, calls = scripted([ClientHTTPResponse(504, ""), failed(), ClientHTTPResponse(200, '{"partial":'), succeeded()])
    assert client.post_messages(request()) == '{"ttsText":"Иван."}'
    assert [call.method for call in calls] == ["POST", "GET", "POST", "GET"]
    assert clock.sleeps == [10]


def test_valid_structured_post_returns_without_recovery(clock: Clock) -> None:
    client, calls = scripted([succeeded()])
    assert client.post_messages(request()) == '{"ttsText":"Иван."}'
    assert [call.method for call in calls] == ["POST"]
    assert clock.sleeps == []


def test_default_and_plain_response_bodies_keep_their_selected_contract(clock: Clock) -> None:
    client, calls = scripted([ClientHTTPResponse(200, "ordinary response")], retries=0)
    assert client.post_messages(request()) == "ordinary response"
    assert len(calls) == 1
    client, calls = scripted([ClientHTTPResponse(200, "ordinary response")])
    assert client.post_messages(ClientMessagesRequest(messages=request().messages)) == "ordinary response"
    assert len(calls) == 1


def test_retries_only_after_saved_transient_failure(clock: Clock) -> None:
    client, calls = scripted([ClientHTTPResponse(504, ""), failed(), succeeded()])
    assert client.post_messages(request()) == '{"ttsText":"Иван."}'
    assert [call.method for call in calls] == ["POST", "GET", "POST"]
    assert calls[0].data == calls[2].data
    assert calls[0].get_header("X-llm-proxy-request-timeout-seconds") == "900"
    assert clock.sleeps == [10]


@pytest.mark.parametrize("response", [
    ClientHTTPResponse(409, '{"error":{"code":"structured_request_outcome_unknown","state":"uncertain"}}'),
    failed(cause="provider_error", status=502),
    failed(cause="invalid_output", status=502),
    ClientHTTPResponse(401, ""),
    ClientHTTPResponse(410, '{"error":{"code":"hosted_result_expired"}}'),
    ClientHTTPResponse(404, '{"error":{"code":"different_error"}}'),
])
def test_stops_on_final_status_without_another_post(clock: Clock, response: ClientHTTPResponse) -> None:
    client, calls = scripted([ClientHTTPResponse(504, ""), response])
    with pytest.raises(LLMProxyHTTPError) as caught:
        client.post_messages(request())
    assert caught.value.status_code == response.status_code
    assert [call.method for call in calls] == ["POST", "GET"]
    assert clock.sleeps == []


def test_read_failure_retry_budget_is_shared_with_new_provider_attempts(clock: Clock) -> None:
    client, calls = scripted([
        ClientHTTPResponse(504, ""), ClientHTTPResponse(503, ""), failed(identifier="attempt-1"),
        ClientHTTPResponse(504, ""), ClientHTTPResponse(429, ""), failed(identifier="attempt-2"),
    ])
    with pytest.raises(LLMProxyHTTPError):
        client.post_messages(request())
    assert [call.method for call in calls] == ["POST", "GET", "GET", "POST", "GET", "GET"]
    assert clock.sleeps == [10, 20, 40]


def test_hosted_retained_failure_does_not_repeat_a_saved_provider_attempt(clock: Clock) -> None:
    client, calls = scripted([ClientHTTPResponse(504, ""), failed(), failed(), failed()])
    with pytest.raises(LLMProxyHTTPError):
        client.post_messages(request())
    assert [call.method for call in calls] == ["POST", "GET", "POST", "GET"]
    assert clock.sleeps == [10]


def test_direct_reads_allow_four_attempts_and_honor_retry_after(clock: Clock) -> None:
    client, calls = scripted([
        ClientHTTPResponse(429, "", {"Retry-After": "25"}), ClientHTTPResponse(503, ""),
        ClientHTTPResponse(404, '{"error":{"code":"structured_request_not_found"}}'), succeeded(),
    ])
    assert client.get_text_request(request().idempotency_key).state == "succeeded"
    assert len(calls) == 4
    assert clock.sleeps == [25, 20, 40]


def test_direct_reads_honor_http_date_retry_after(clock: Clock) -> None:
    when = datetime.fromtimestamp(1796260035.0, timezone.utc).strftime("%a, %d %b %Y %H:%M:%S GMT")
    client, _ = scripted([ClientHTTPResponse(429, "", {"Retry-After": when}), succeeded()])
    assert client.get_text_request(request().idempotency_key).state == "succeeded"
    assert clock.sleeps == [35]


@pytest.mark.parametrize("header", ["9" * 309, "9" * 6000, str(int(threading.TIMEOUT_MAX) + 1)], ids=["infinite", "oversized", "finite-platform-overflow"])
def test_unrepresentable_cooldown_returns_original_error_without_retry(clock: Clock, header: str) -> None:
    client, calls = scripted([ClientHTTPResponse(429, "", {"Retry-After": header})])
    with pytest.raises(LLMProxyHTTPError) as caught:
        client.get_text_request(request().idempotency_key)
    assert caught.value.status_code == 429
    assert caught.value.headers["retry-after"] == header
    assert len(calls) == 1
    assert clock.sleeps == []


def test_platform_cooldown_boundary_can_be_honored(clock: Clock) -> None:
    header = str(int(threading.TIMEOUT_MAX))
    client, calls = scripted([ClientHTTPResponse(429, "", {"Retry-After": header}), succeeded()])
    assert client.get_text_request(request().idempotency_key).state == "succeeded"
    assert len(calls) == 2
    assert clock.sleeps == [float(header)]
    assert all(math.isfinite(delay) for delay in clock.sleeps)


def test_sleep_overflow_returns_last_typed_error(clock: Clock, monkeypatch: pytest.MonkeyPatch) -> None:
    client, calls = scripted([ClientHTTPResponse(429, "")])

    def unavailable_sleep(seconds: float) -> None:
        raise OverflowError("platform wait cannot be represented")

    monkeypatch.setattr("llm_proxy_client.client.time.sleep", unavailable_sleep)
    with pytest.raises(LLMProxyHTTPError) as caught:
        client.get_text_request(request().idempotency_key)
    assert caught.value.status_code == 429
    assert len(calls) == 1


@pytest.mark.parametrize("outcomes,expected_status,expected_methods", [
    ([ClientHTTPResponse(504, "", {"Retry-After": "10"})], 504, ["POST"]),
    ([ClientHTTPResponse(504, ""), ClientHTTPResponse(503, "")], 503, ["POST", "GET"]),
    ([ClientHTTPResponse(504, ""), failed()], 504, ["POST", "GET"]),
])
def test_oversleep_stops_before_another_request(
    clock: Clock, monkeypatch: pytest.MonkeyPatch, outcomes: list[ClientHTTPResponse | Exception],
    expected_status: int, expected_methods: list[str],
) -> None:
    client, calls = scripted(outcomes)

    def oversleep(seconds: float) -> None:
        clock.seconds += seconds + 901

    monkeypatch.setattr("llm_proxy_client.client.time.sleep", oversleep)
    with pytest.raises(LLMProxyHTTPError) as caught:
        client.post_messages(request())
    assert caught.value.status_code == expected_status
    assert [call.method for call in calls] == expected_methods


def test_pending_oversleep_returns_its_last_receipt(clock: Clock, monkeypatch: pytest.MonkeyPatch) -> None:
    client, calls = scripted([pending()])

    def oversleep(seconds: float) -> None:
        clock.seconds += seconds + 901

    monkeypatch.setattr("llm_proxy_client.client.time.sleep", oversleep)
    with pytest.raises(LLMProxyRequestPendingError) as caught:
        client.post_messages(request())
    assert caught.value.snapshot.proxy_request_id == "attempt-1"
    assert [call.method for call in calls] == ["POST"]


def test_direct_read_returns_valid_pending_without_polling(clock: Clock) -> None:
    client, calls = scripted([pending()])
    assert client.get_text_request(request().idempotency_key).state == "dispatched"
    assert len(calls) == 1
    assert clock.sleeps == []


def test_direct_read_exhaustion_returns_the_last_error(clock: Clock) -> None:
    client, calls = scripted([ClientHTTPResponse(status, "") for status in (503, 504, 429, 502)])
    with pytest.raises(LLMProxyHTTPError) as caught:
        client.get_text_request(request().idempotency_key)
    assert caught.value.status_code == 502
    assert len(calls) == 4
    assert clock.sleeps == [10, 20, 40]


def test_missing_result_never_submits_again(clock: Clock) -> None:
    missing = ClientHTTPResponse(404, '{"error":{"code":"structured_request_not_found"}}')
    client, calls = scripted([ClientHTTPResponse(504, ""), missing, missing, missing, missing])
    with pytest.raises(LLMProxyHTTPError):
        client.post_messages(request())
    assert [call.method for call in calls] == ["POST", "GET", "GET", "GET", "GET"]
    assert clock.sleeps == [10, 20, 40]


def test_confirmed_transient_provider_attempts_stop_at_four_submissions(clock: Clock) -> None:
    outcomes: list[ClientHTTPResponse | Exception] = []
    for index in range(4):
        outcomes.extend((ClientHTTPResponse(504, ""), failed(identifier=f"attempt-{index}")))
    client, calls = scripted(outcomes)
    with pytest.raises(LLMProxyHTTPError):
        client.post_messages(request())
    assert [call.method for call in calls] == ["POST", "GET"] * 4
    assert clock.sleeps == [10, 20, 40]


def test_async_request_keeps_its_pending_handoff(clock: Clock) -> None:
    client, calls = scripted([pending()])
    asynchronous = ClientMessagesRequest(
        messages=request().messages, structured_output=request().structured_output,
        idempotency_key=request().idempotency_key, respond_async=True,
    )
    with pytest.raises(LLMProxyRequestPendingError):
        client.post_messages(asynchronous)
    assert len(calls) == 1
    assert clock.sleeps == []


def test_retryable_attempt_keeps_the_original_reconciliation_deadline(clock: Clock) -> None:
    calls: list[str] = []
    outcomes = [ClientHTTPResponse(504, ""), failed(), ClientHTTPResponse(504, ""), succeeded()]

    def opener(outbound: urllib.request.Request, *, timeout: float | None = None) -> ClientHTTPResponse:
        calls.append(outbound.method)
        if len(calls) == 3:
            clock.seconds += 900
        return outcomes.pop(0)

    client = Client(ClientConfig(base_url="http://localhost", secret="secret", structured_request_retries=3), opener)
    with pytest.raises(LLMProxyHTTPError) as failure:
        client.post_messages(request())
    assert failure.value.status_code == 504
    assert calls == ["POST", "GET", "POST"]


def test_post_recovery_polls_pending_then_returns_saved_result(clock: Clock) -> None:
    client, calls = scripted([ClientHTTPResponse(504, ""), pending({"Retry-After": "21"}), pending(), succeeded()])
    assert client.post_messages(request()) == '{"ttsText":"Иван."}'
    assert [call.method for call in calls] == ["POST", "GET", "GET", "GET"]
    assert clock.sleeps == [21, 20]


def test_pending_stops_at_request_reconciliation_budget(clock: Clock) -> None:
    client, calls = scripted([ClientHTTPResponse(504, ""), pending({"Retry-After": "1000"})])
    with pytest.raises(LLMProxyRequestPendingError):
        client.post_messages(request())
    assert [call.method for call in calls] == ["POST", "GET"]
    assert clock.sleeps == []


def test_status_payload_errors_use_the_read_retry_budget(clock: Clock) -> None:
    client, calls = scripted([
        ClientHTTPResponse(200, "{}"), ClientHTTPResponse(202, "invalid", {"Retry-After": "24"}),
        LLMProxyTransportError("truncated"), succeeded(),
    ])
    assert client.get_text_request(request().idempotency_key).state == "succeeded"
    assert len(calls) == 4
    assert clock.sleeps == [10, 24, 40]


def test_default_and_plain_requests_keep_single_submission(clock: Clock) -> None:
    client, calls = scripted([ClientHTTPResponse(504, "")], retries=0)
    with pytest.raises(LLMProxyHTTPError):
        client.post_messages(request())
    assert len(calls) == 1
    client, calls = scripted([ClientHTTPResponse(504, "")])
    with pytest.raises(LLMProxyHTTPError):
        client.post_messages(ClientMessagesRequest(messages=(ClientMessage(role="user", content="plain"),)))
    assert len(calls) == 1


@pytest.mark.parametrize("retries", [-1, True, 1.5, "3"])
def test_retry_configuration_rejects_invalid_values(retries: Any) -> None:
    with pytest.raises(LLMProxyClientError, match="structured_request_retries"):
        ClientConfig(base_url="http://localhost", secret="private-key", structured_request_retries=retries)


@pytest.mark.parametrize("first_status", [200, 429, 401])
def test_truncated_error_response_retains_retry_after(clock: Clock, first_status: int) -> None:
    calls: list[str] = []

    class Handler(BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            calls.append(self.command)
            if len(calls) == 1:
                self.send_response(first_status)
                self.send_header("Content-Length", "100")
                self.send_header("Retry-After", "31")
                self.send_header("Connection", "close")
                self.end_headers()
                self.wfile.write(b"truncated")
                self.close_connection = True
                return
            output = b'{"ttsText":"saved"}'
            self.send_response(200)
            self.send_header("Content-Length", str(len(output)))
            self.send_header("X-LLM-Proxy-Structured-Request-State", "succeeded")
            self.end_headers()
            self.wfile.write(output)

        def log_message(self, format: str, *args: object) -> None:
            pass

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        client = Client(ClientConfig(base_url=f"http://127.0.0.1:{server.server_port}", secret="secret", structured_request_retries=3))
        if first_status == 401:
            with pytest.raises(LLMProxyHTTPError) as caught:
                client.get_text_request("original-key")
            assert caught.value.status_code == 401
        else:
            assert client.get_text_request("original-key").state == "succeeded"
    finally:
        server.shutdown()
        server.server_close()
        thread.join()
    assert calls == (["GET"] if first_status == 401 else ["GET", "GET"])
    assert clock.sleeps == ([] if first_status == 401 else [31])


def test_clean_eof_without_content_length_reconciles_incomplete_json(clock: Clock) -> None:
    calls: list[tuple[str, str | None]] = []

    class Handler(BaseHTTPRequestHandler):
        def do_POST(self) -> None:
            self.rfile.read(int(self.headers["Content-Length"]))
            calls.append((self.command, self.headers.get("Idempotency-Key")))
            self.send_response(200)
            self.send_header("Connection", "close")
            self.end_headers()
            self.wfile.write(b'{"partial":')
            self.close_connection = True

        def do_GET(self) -> None:
            calls.append((self.command, self.headers.get("Idempotency-Key")))
            saved = b'{"ttsText":"saved"}'
            self.send_response(200)
            self.send_header("Content-Length", str(len(saved)))
            self.send_header("X-LLM-Proxy-Structured-Request-State", "succeeded")
            self.end_headers()
            self.wfile.write(saved)

        def log_message(self, format: str, *args: object) -> None:
            pass

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        client = Client(ClientConfig(base_url=f"http://127.0.0.1:{server.server_port}", secret="secret", structured_request_retries=3))
        assert client.post_messages(request()) == '{"ttsText":"saved"}'
    finally:
        server.shutdown()
        server.server_close()
        thread.join()
    assert calls == [("POST", request().idempotency_key), ("GET", request().idempotency_key)]
