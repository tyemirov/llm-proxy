# LLM Proxy Python SDK

Install the selected release wheel with `pip install <wheel>`. The SDK supports Python 3.11 and later.

```python
from llm_proxy_client import Client, ClientConfig, TypedOperations

client = Client(ClientConfig(base_url=app_config.proxy_url, secret=app_config.tenant_key))
result = TypedOperations.GET_TENANT_ASSET.call(client, {"path": {"asset_id": asset_id}})
```

`llm_proxy_client.models` contains the operation inputs and response models. Configure the tenant API key (`LLM_PROXY_API_KEY`) in the host's existing private configuration. Use a recovery policy and the original identity to read the status of accepted work. [Client guide](https://github.com/tyemirov/llm-proxy/blob/master/docs/client-guide.md)
