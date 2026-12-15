# Protocol examples

The YAML files and icon mappings here are fixed inputs for tests of wire formats, previous database states, provider responses and browser interactions. They can name retired models. Change them when a protocol scenario changes.

For a routine [catalog refresh](../../../docs/provider-catalog.md#refresh-models), edit the service configuration. The shipped-catalog tests read `configs/providers.yml` and `configs/config.yml` directly. They compare public discovery, management defaults, provider routing, saved selections, prepaid eligibility, prices and rendered identities with those inputs. The live harness also uses the service catalog.

In Go tests, use `testfixtures.ShippedProviderCatalog(t)` or `internalShippedProviderCatalog(t)` for the current service. Use `testfixtures.ProviderCatalog(t)` or `internalCanonicalProviderCatalog()` for a fixed protocol example.
