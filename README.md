![Azure Translator for CLIProxyAPI. Translate in batches. Keep every line break.](docs/assets/cover.svg)

# Azure Translator for CLIProxyAPI

Translate a batch of strings with Microsoft Azure Translator through `POST /v1/chat/completions`. The `azure-translator` model accepts one structured JSON batch per request and returns the items in order, preserving ID types, blank lines and line breaks. It supports non-streaming requests only.

[Quick start](#quick-start) · [Installation](docs/installation.md) · [Request format and limits](docs/protocol.md) · [MIT license](LICENSE)

## Requirements

- A standalone Linux x86-64 CLIProxyAPI host with [native plugin support](docs/development.md#host-interfaces).
- Access to the standard CLIProxyAPI management panel over HTTPS or trusted loopback.
- An Azure Translator subscription key and the resource region if required.

## Quick start

The Plugin Store installs a published release. Your host needs access to the registry and release assets.

1. Go to **Config Panel → Visual → Advanced & Experimental → Plugins**. Turn on **Enable Plugin System** and add this URL under **Third-party Plugin Sources**.

   ```text
   https://raw.githubusercontent.com/SinghimL/cpa-azure-translator/main/registry.json
   ```

2. Save your changes and confirm the configuration update. Open **Plugins → Store**. The catalog loads automatically.
3. Find **Azure Translator**, select **Install** and choose **Latest stable**. Review the third-party source warning. If you trust the source, type `SinghimL/cpa-azure-translator` to confirm. Check that the plugin is enabled under **Plugins → Installed**.
4. Open **Azure Translator** in the sidebar. Select **Manage settings**, enter your CLIProxyAPI management key and select **Unlock settings**.
5. Choose a translation endpoint, enter the resource region if required, add your Azure subscription key and select **Save settings**.

**Configured** confirms local validation. Azure checks the key on the first nonblank translation.

You can also [build from source](docs/development.md#build-the-library) and [install the library manually](docs/installation.md#manual-installation).

## Translate a batch

Give each item a unique ID within the batch. You can mix integers with strings such as `button.save` so your app can match each translation to the right UI element.

Set `CPA_BASE_URL` to your gateway URL including `/v1` and `CPA_API_KEY` to a gateway client key. This shell example uses `curl` and `jq`. It sends Spanish text to Azure and may consume quota.

```sh
curl -fsS "$CPA_BASE_URL/chat/completions" \
  -H "Authorization: Bearer $CPA_API_KEY" \
  -H "Content-Type: application/json" \
  --data-binary @- <<'JSON' | jq -e '.choices[0].message.content | fromjson'
{
  "model": "azure-translator",
  "stream": false,
  "messages": [
    {
      "role": "user",
      "content": "{\"source\":\"es\",\"target\":\"en\",\"items\":[{\"id\":1,\"text\":\"Bienvenido\"},{\"id\":\"button.save\",\"text\":\"Guardar cambios\"},{\"id\":\"button.cancel\",\"text\":\"Cancelar\"},{\"id\":\"dialog.confirm\",\"text\":\"¿Cancelar la edición?\\r\\nSe perderán los cambios.\"}]}"
    }
  ]
}
JSON
```

The decoded result preserves the IDs, item order and line break in the confirmation dialog. Wording may vary.

```json
{
  "items": [
    { "id": 1, "text": "Welcome" },
    { "id": "button.save", "text": "Save changes" },
    { "id": "button.cancel", "text": "Cancel" },
    { "id": "dialog.confirm", "text": "Cancel editing?\r\nYour changes will be lost." }
  ]
}
```

Use **Language Lookup** to find language codes offline. **Copy full request** copies a complete request body for your API client. See the [JavaScript example](docs/protocol.md#build-a-request) for constructing batches programmatically.

## Privacy

The server stores the Azure key in plaintext in a [restricted settings file](docs/installation.md#key-storage). The management API never returns its value. Use only a gateway client key in application requests.

The plugin sends nonblank lines directly to the selected Azure endpoint over HTTPS. Item IDs, system prompts and gateway credentials stay out of Azure requests. The plugin bypasses host proxy settings and never retries automatically or switches endpoints.

Independent community plugin for [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI). This project is not affiliated with Microsoft.
