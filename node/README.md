# LLM Proxy Node.js SDK

This ESM package requires Node.js 22 or later.

```javascript
import { Client, ClientConfig, Operation } from "llm-proxy-client";

const client = new Client(new ClientConfig({
  baseURL: configuration.baseURL,
  secret: configuration.tenantKey,
}));
const result = await client.callTyped(Operation.PostV2Messages, {
  query: { format: "text/plain" },
  body: { json: { messages: [{ role: "user", content: "Summarize this." }] } },
});
if (result.status === 200 && result.mediaType === "text/plain") {
  console.log(result.value, result.response.completion);
}
```

`Client.callTyped` uses the generated TypeScript input and result for its operation. Results select their representation by HTTP status and content type. The `response` field retains immutable headers and exact bytes. HTTP 202 remains available through `response.pending`.

Integral JSON numbers outside JavaScript's safe integer range decode as
`bigint`. Supply `bigint` values in JSON request bodies to serialize those
integers exactly.

`LLMProxyHTTPError.response` contains the failure response and `code` exposes the stable server code. Use `recoverStatus` with the original key or resource ID and a bounded policy. `submitAndRecoverNative` reconciles accepted or ambiguous submissions by their original key. An `AbortSignal` stops local waiting, and `RecoveryError` retains the last observation.

`ClientMessage`, `ClientMessagesRequest`, and `Client.postMessages` provide
a validated text-only convenience interface. A configured model profile uses
the application's injected asynchronous reader on every request.

Install a prepared tarball with `npm install ./llm-proxy-client-0.1.0.tgz`.
The repository's package qualification installs that artifact in a separate
JavaScript and TypeScript consumer and runs the shared fixture suite.

## Package preparation

From the repository root, run `make test-node-sdk-package`, then prepare the
tarball in the selected output directory.

```sh
make node-sdk-artifacts NODE_SDK_ARTIFACT_DIR="$artifact_dir"
npm publish "$artifact_dir/llm-proxy-client-0.1.0.tgz" --dry-run --ignore-scripts --registry=https://registry.npmjs.org/
```

For an authorized npm publication, verify the account with `npm whoami` and
check version availability with `npm view llm-proxy-client@0.1.0 version`.
Use the same registry for both commands. Publish the qualified tarball with
`npm publish "$artifact_dir/llm-proxy-client-0.1.0.tgz" --ignore-scripts --registry=https://registry.npmjs.org/`.
