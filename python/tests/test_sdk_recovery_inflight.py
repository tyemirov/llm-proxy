"""Exercise caller interruption while the installed transport receives an active response."""

import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import pytest

from llm_proxy_client import Client, ClientConfig, Operation, RecoveryError, RecoveryPolicy, RecoveryTarget, recover_status


@pytest.mark.parametrize("cancelled", [False, True])
def test_recovery_interrupts_inflight_stream(cancelled: bool) -> None:
    cancellation = threading.Event()
    body_started = threading.Event()
    completed = threading.Event()
    stop_body = threading.Event()
    payload = b'{"value":"oooooooooooooooooo"}'

    class SlowStatus(BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(payload)))
            self.end_headers()
            try:
                for byte in payload:
                    self.wfile.write(bytes((byte,)))
                    self.wfile.flush()
                    body_started.set()
                    if stop_body.wait(0.04):
                        return
                completed.set()
            except (BrokenPipeError, ConnectionResetError):
                return

        def log_message(self, *_args: object) -> None:
            return

    server = ThreadingHTTPServer(("127.0.0.1", 0), SlowStatus)
    server.daemon_threads = False
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    timer = threading.Timer(0.20, cancellation.set)
    if cancelled:
        timer.start()
    try:
        client = Client(ClientConfig(base_url=f"http://127.0.0.1:{server.server_port}", secret="fixture-key"))
        with pytest.raises(RecoveryError) as failure:
            recover_status(client, RecoveryTarget(Operation.GET_V2_STRUCTURED_REQUEST, "streaming-original"),
                           RecoveryPolicy(1, 0.75 if cancelled else 0.25), cancellation=cancellation)
        assert body_started.is_set()
        assert not completed.is_set()
        assert failure.value.outcome == ("cancelled" if cancelled else "deadline")
        assert failure.value.observation.identity == "streaming-original"
        assert failure.value.observation.response is None
    finally:
        stop_body.set()
        if cancelled:
            timer.cancel()
            timer.join()
        server.shutdown()
        thread.join()
        server.server_close()
