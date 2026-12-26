[Overview](../README.md) · [Request format](protocol.md) · [Build from source](development.md)

# Installation

Use a standalone Linux x86-64 host with [compatible native plugin interfaces](development.md#host-interfaces). The plugin runs inside the host process. Install only trusted builds and use one installation method per host.

## Plugin store

The store requires a published release and access to its registry and assets. On a host that allows custom sources, add the following URL to the existing store sources.

```text
https://raw.githubusercontent.com/SinghimL/cpa-azure-translator/main/registry.json
```

Save your changes and open **Plugins → Store**. The catalog loads automatically. Follow the [Quick start](../README.md#quick-start) to confirm the third-party source and install **Azure Translator**. The [registry](../registry.json) is a custom source. Leave the versioned library and installation metadata under store management.

## Manual installation

Choose one source for `azure-translator.so`.

- **Release archive** — Download the Linux amd64 ZIP and `checksums.txt` from the same [release](https://github.com/SinghimL/cpa-azure-translator/releases). Follow the extraction steps below.
- **Local build** — [Build the library](development.md#build-the-library) and use `dist/linux_amd64/azure-translator.so` directly.

For a release download, run these commands in a directory containing only the ZIP and checksum file.

```sh
sha256sum -c checksums.txt
unzip -Z1 azure-translator_*_linux_amd64.zip
```

Continue only if the checksum matches and the archive lists exactly one root entry named `azure-translator.so`. Extract that file and place it under `linux/amd64/` inside the host's configured `plugins.dir`. With the default directory the path is

```text
plugins/linux/amd64/azure-translator.so
```

Make the file readable by the host service account. Merge these keys into the host configuration, preserving any other plugins and directory settings.

```yaml
plugins:
  enabled: true
  configs:
    azure-translator:
      enabled: true
```

Apply the configuration and confirm that **Azure Translator** appears in the sidebar. If the host has not loaded the library, restart it and check the plugin directory, architecture and both enable switches.

## Manage settings

Open the standard management panel over HTTPS or trusted loopback. The standalone page is available at `/v0/resource/plugins/azure-translator/settings`. Serve it and the management API from the same origin. The browser sends same-origin cookies and refuses redirects on management requests.

1. Choose **Manage settings** and unlock with your CLIProxyAPI management key. The page keeps this key in memory until you lock settings or leave.
2. Choose a [translation endpoint](https://learn.microsoft.com/en-us/azure/ai-services/translator/region-support). Enter the region code assigned to your Azure resource if it requires a region header.
3. Enter the Azure subscription key, select **Save settings**, then **Lock settings**. Saved changes take effect immediately.

To rotate the key, enter a replacement. A blank key field keeps the saved key. Select **Paused** and save to suspend translation, or choose **Remove key** to clear the saved settings. The model may still appear in `GET /v1/models` while paused. Requests return `503 configuration_error` until an endpoint and key are set.

## Key storage

The host protects the settings and language APIs with management authentication. The public page includes static assets, language codes and an example request. Settings responses indicate whether a key exists without returning the key.

The service stores `settings.json` in `$XDG_CONFIG_HOME/cpa-azure-translator` or `$HOME/.config/cpa-azure-translator`. To override this location, set `CPA_AZURE_TRANSLATOR_DIR` to an absolute, private directory writable by the service account. Use a separate persistent directory per instance.

**The file contains the Azure key in plaintext.** Keep it outside web roots and source trees. On Linux the plugin creates the directory with mode `0700` and the file with mode `0600`. Protect backups. Uninstalling the library leaves the settings file in place.

## Network and logging

The host needs direct HTTPS access to the selected Azure endpoint. The plugin uses its own HTTP client with certificate verification, no redirects and no automatic retries. Host proxy settings do not apply. An in-flight translation may still consume quota after a client disconnects.

The plugin does not log input text or credentials. Review host and reverse proxy logging before processing sensitive text. See [request errors](protocol.md#errors) for common configuration and upstream issues.
