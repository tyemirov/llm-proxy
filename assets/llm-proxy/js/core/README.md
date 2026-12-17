# Management application core modules

Core modules contain browser-independent contracts or integration boundaries
used by the management UI:

| Module | Responsibility |
| --- | --- |
| `assignmentDefaults.js` | Describe the tenant defaults that a provider assignment set. |
| `backendClient.js` | Send protected management requests through `MPRUI.authenticatedFetch` and decode boundary responses. |
| `billingVisibility.js` | Select the billing panels that apply to the account and tenant. |
| `loadRecovery.js` | Classify retryable application load failures and compute bounded recovery delays. |
| `managementProfile.js` | Validate account, tenant profile, provider catalog, and routing-default payloads and construct current profile projections. |
| `mprShell.js` | Integrate with the MPR UI authentication and user-menu contract. |
| `runtimeTransition.js` | Dispatch the management-ready transition. |
| `timestamps.js` | Format validated RFC 3339 timestamps for display in UTC. |

UI modules consume these contracts after boundary validation and do not call
`fetch` directly. Each `*.test.mjs` file holds the `node --test` unit tests of
its module.

The header owns shared session recovery. The backend authorizes management
requests before domain work. The client declares
`mutationReplay: "authorization-before-domain-work"` for that contract.
Runtime config uses a public request before the header initializes.
