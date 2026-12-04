"""Bounded recovery for accepted work through its original identity."""

from __future__ import annotations

from dataclasses import dataclass, replace
from queue import Empty, Queue
from threading import Event, Thread
from time import monotonic
from typing import Literal, Never

from ._sdk_operations import Operation
from .application_sdk import SDKHTTPError, SDKRequest, SDKResponse
from .client import Client, LLMProxyClientError, LLMProxyTransportError, _retry_after_seconds, _retryable_read_status

_IDEMPOTENCY_KEY = "idempotency-key"
_PROVIDER_FAILURE = "structured_request_failed"
_UNCERTAIN_FAILURE = "structured_request_outcome_unknown"
_STATUS_PATHS = {
    Operation.GET_V2_STRUCTURED_REQUEST: "",
    Operation.GET_TENANT_MEDIA_OPERATION: "operation_id",
    Operation.GET_QUOTED_EXECUTION: "quote_id",
    Operation.GET_FINANCIAL_QUOTE_BY_KEY: "",
    Operation.GET_APPLICATION_FINANCIAL_REQUEST_BY_IDEMPOTENCY: "",
}

RecoveryOutcome = Literal["uncertain", "exhausted", "deadline", "cancelled", "http_failure"]


@dataclass(frozen=True)
class RecoveryPolicy:
    """The maximum reads and total elapsed budget for a recovery attempt."""

    max_reads: int
    timeout_seconds: float


@dataclass(frozen=True)
class RecoveryTarget:
    """An existing request status operation and the original key or resource ID."""

    operation: Operation
    identity: str


@dataclass(frozen=True)
class RecoveryObservation:
    """The last complete HTTP response, observed operation, and original identity."""

    identity: str
    observed_operation: Operation | None = None
    response: SDKResponse | None = None


class RecoveryError(RuntimeError):
    """Recovery ended while the original identity remained available to the caller."""

    def __init__(self, outcome: RecoveryOutcome, observation: RecoveryObservation) -> None:
        self.outcome = outcome
        self.observation = observation
        super().__init__(f"sdk_recovery: {outcome}")


def _header(request: SDKRequest, name: str) -> str:
    return next((value for key, value in request.headers.items() if key.lower() == name), "")


def _delay(response: SDKResponse | None) -> float:
    return max(0.025, _retry_after_seconds(response.headers) if response else 0.0)


def _still_unconfirmed(error: BaseException, operation: Operation) -> bool:
    if isinstance(error, LLMProxyTransportError):
        return True
    return isinstance(error, SDKHTTPError) and _retryable_read_status(
        error.status_code, error.proxy_error_code, structured=operation is Operation.GET_V2_STRUCTURED_REQUEST,
    )


def _terminal(error: BaseException) -> RecoveryOutcome:
    if isinstance(error, SDKHTTPError) and error.proxy_error_code == _UNCERTAIN_FAILURE:
        return "uncertain"
    return "http_failure"


def _pending(operation: Operation, response: SDKResponse) -> bool:
    if operation is not Operation.GET_TENANT_MEDIA_OPERATION:
        return response.pending
    payload = response.json()
    state = payload.get("state") if isinstance(payload, dict) else None
    if state in ("queued", "running"):
        return True
    if state in ("succeeded", "failed", "cancelled", "uncertain"):
        return False
    raise LLMProxyTransportError("sdk_media_recovery_state_invalid")


class _RecoverySession:
    def __init__(self, client: Client, target: RecoveryTarget, policy: RecoveryPolicy, cancellation: Event | None) -> None:
        if target.operation not in _STATUS_PATHS or not target.identity or type(policy.max_reads) is not int or not 1 <= policy.max_reads <= 64 or not 0 < policy.timeout_seconds <= 2_147_483:
            raise LLMProxyClientError("invalid recovery target or policy")
        self.client = client
        self.target = target
        self.limit = monotonic() + policy.timeout_seconds
        self.remaining = policy.max_reads
        self.cancellation = cancellation if cancellation is not None else Event()
        self.observation = RecoveryObservation(target.identity)

    def fail(self, outcome: RecoveryOutcome, cause: BaseException | None = None) -> Never:
        raise RecoveryError(outcome, self.observation) from cause

    def check_interrupted(self) -> None:
        if self.cancellation.is_set():
            self.fail("cancelled")
        if monotonic() >= self.limit:
            self.fail("deadline")

    def exchange(self, operation: Operation, request: SDKRequest) -> SDKResponse:
        self.check_interrupted()
        timeout = self.limit - monotonic()
        if request.timeout_seconds is not None:
            timeout = min(timeout, request.timeout_seconds)
        bounded = replace(request, timeout_seconds=max(timeout, 0.001))
        result: Queue[SDKResponse | Exception] = Queue(maxsize=1)

        def execute() -> None:
            try:
                result.put_nowait(self.client.call(operation, bounded))
            except Exception as error:
                result.put_nowait(error)

        # A blocking transport's socket timeout is an inactivity limit. The caller's
        # recovery deadline stays fixed even while a response arrives in small chunks.
        Thread(target=execute, name="llm-proxy-recovery-exchange", daemon=True).start()
        while True:
            try:
                response = result.get(timeout=max(0, min(0.025, self.limit - monotonic())))
                break
            except Empty:
                self.check_interrupted()

        if isinstance(response, SDKHTTPError):
            self.observation = RecoveryObservation(self.target.identity, operation, response.response)
        if isinstance(response, Exception):
            self.check_interrupted()
            raise response
        self.observation = RecoveryObservation(self.target.identity, operation, response)
        self.check_interrupted()
        return response

    def wait(self, response: SDKResponse | None) -> None:
        self.cancellation.wait(max(0.0, min(self.limit - monotonic(), _delay(response))))
        self.check_interrupted()

    def reconcile(self) -> RecoveryObservation:
        operation = self.target.operation
        identity = self.target.identity
        name = _STATUS_PATHS[operation]
        request = SDKRequest(path={name: identity}) if name else SDKRequest(headers={_IDEMPOTENCY_KEY: identity})
        outcome: RecoveryOutcome = "uncertain"
        cause: BaseException | None = None
        while self.remaining > 0:
            self.remaining -= 1
            response: SDKResponse | None = None
            try:
                response = self.exchange(operation, request)
            except (SDKHTTPError, LLMProxyTransportError) as error:
                if not _still_unconfirmed(error, operation):
                    self.fail(_terminal(error), error)
                outcome, cause = "uncertain", error
                response = error.response if isinstance(error, SDKHTTPError) else None
            else:
                try:
                    if not _pending(operation, response):
                        return self.observation
                except LLMProxyTransportError as error:
                    self.fail("uncertain", error)
                outcome, cause = "exhausted", None
            if self.remaining > 0:
                self.wait(response)
        self.fail(outcome, cause)


def recover_status(client: Client, target: RecoveryTarget, policy: RecoveryPolicy, *, cancellation: Event | None = None) -> RecoveryObservation:
    """Read a retained resource, stopping locally when the caller cancels."""
    return _RecoverySession(client, target, policy, cancellation).reconcile()


def submit_and_recover_native(client: Client, request: SDKRequest, policy: RecoveryPolicy, *, allow_confirmed_retry: bool = False,
                              cancellation: Event | None = None) -> RecoveryObservation:
    """Submit once, reconcile the key, and allow an explicit confirmed repeat."""
    identity = _header(request, _IDEMPOTENCY_KEY)
    if not identity:
        raise LLMProxyClientError("native recovery requires an idempotency key")
    target = RecoveryTarget(Operation.GET_V2_STRUCTURED_REQUEST, identity)
    session = _RecoverySession(client, target, policy, cancellation)
    retry = allow_confirmed_retry and _header(request, "prefer") != "respond-async"
    while True:
        try:
            if not session.exchange(Operation.POST_V2_MESSAGES, request).pending:
                return session.observation
        except (SDKHTTPError, LLMProxyTransportError) as error:
            if not _still_unconfirmed(error, Operation.POST_V2_MESSAGES):
                session.fail(_terminal(error), error)
        try:
            return session.reconcile()
        except RecoveryError as error:
            cause = error.__cause__
            response = error.observation.response
            if not (retry and isinstance(cause, SDKHTTPError) and cause.proxy_error_code == _PROVIDER_FAILURE
                    and response and response.headers.get("x-llm-proxy-retry-allowed") == "same-intent"):
                raise
            retry = False
            session.wait(response)
