[Overview](../README.md) · [Installation](installation.md) · [Build from source](development.md)

# Batch translation API

Send a batch of text to `POST /v1/chat/completions`. The model ID selects the translator. Keep any application metadata in your client and match the results by ID.

## Build a request

```js
const batch = {
  source: "es",
  target: "en",
  items: [
    { id: 7, text: "Guardar cambios" },
    { id: "7", text: "¿Cancelar la edición?\r\nSe perderán los cambios." }
  ]
}

const body = JSON.stringify({
  model: "azure-translator",
  stream: false,
  messages: [
    { role: "user", content: JSON.stringify(batch) }
  ]
})
```

Send `body` as UTF-8 JSON. The inner object becomes a string because Chat Completions expects text in `message.content`. See the [complete request](../examples/translate.json).

| Field | Rule |
|---|---|
| `source` | Language code or `auto`. Automatic detection omits Azure's `from` parameter. |
| `target` | One target language code, such as `en` for English. |
| `items` | Nonempty ordered array. Every item has exactly `id` and `text`. |
| `id` | Nonblank string or integer from −9007199254740991 to 9007199254740991. Unique by type and value within a batch. |
| `text` | Unicode string. Empty strings and blank lines are valid. |

The inner object accepts only `source`, `target` and `items`. Field names are case-sensitive. Duplicate JSON keys, malformed UTF-8 and unpaired surrogate escapes are rejected.

Use a single `user` message. The plugin ignores system instructions and generation settings. Omit `n` or set it to the integer `1`. Omit tools, function calls and `response_format`. Streaming is unsupported.

## Language codes

Open **Language Lookup** in Azure Translator and search by code, English name or native name. For example, search for `Español` and copy `es`. Use `auto` only for the source language. Azure determines which codes it supports.

The [bundled list](../internal/management/web/languages.json) contains 156 translation languages from the [Microsoft Translator Languages API](https://learn.microsoft.com/en-us/azure/ai-services/translator/reference/v3-0-languages). Searches run locally, even before you unlock settings.

To update the list, unlock settings, save an endpoint and select **Refresh list**. The server requests the translation languages from that endpoint without a subscription key, search terms or translation text. It caches the result in memory per endpoint. A failed refresh leaves the available list intact.

## Read the response

Require HTTP 200, exactly one choice, `finish_reason: "stop"` and an assistant message with string content. Decode `choices[0].message.content` once. The result contains a single `items` array.

Before using a response, check the item count, order, ID types and values, line separators and blank lines against the input. If any check fails, keep the original text.

The translator sends one entry per nonblank line in a single Azure request. It copies gaps and separators from the original text. A blank batch skips Azure. The host can receive `metered_chars` when Azure supplies a valid usage header. Clients should not rely on token counts.

## Limits

| Scope | Limit |
|---|---:|
| Chat Completions payload | 1 MiB |
| Items per batch | 1,000 |
| Nonblank lines per batch | 1,000 |
| Source text, including line breaks | 50,000 UTF-16 code units |
| Azure response | 4 MiB |
| Upstream deadline | 6 seconds |
| Concurrent batches per plugin instance | 8 |

## Errors

Use the HTTP status and `error.code`. Error messages may change.

| HTTP | Code | Client action |
|---|---|---|
| 400 | `invalid_request`, `invalid_payload`, `duplicate_id`, `invalid_language`, `unsupported_stream` | Fix the batch or request options. |
| 404 | `model_not_found` | Check model selection and routing. |
| 413 | `request_too_large` | Split the batch between items. |
| 429 | `insufficient_quota` | Pause this model. Azure returned 403001. |
| 429 | `rate_limit_exceeded` | Honor `Retry-After` when present. |
| 502 | `upstream_auth_error` | Ask the gateway operator to check the Azure credential and region. |
| 502 | `upstream_error` | Keep the original batch. No partial translation is returned. |
| 503 | `configuration_error` | Ask the operator to choose an endpoint and save an Azure key in Azure Translator. |
| 503, 504 | `upstream_unavailable`, `upstream_timeout` | Keep the original text and report the service error. |

Automatic retries are off in the plugin. Check the retry settings of the client and gateway to avoid submitting the same batch more than once.
