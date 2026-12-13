# Astra client video on Responses

This is an **account-level protocol bridge**, not native provider video. A capable
downstream client uses OpenAI's client video wire format. On selected GPT-6.3
accounts the provider sees ordinary metadata and read functions. The client
owns the file, executes the requested reads, and initiates each subsequent turn.
The gateway neither opens files nor starts a model loop. Successful bridged
responses carry `X-Qiandai-Video-Mode: client-function-bridge`.

## Operators

OpenAI accounts default to enabled, including accounts without a saved value.
Use the account's Astra video switch to disable translation for a native
provider (`extra.openai_astra_video_bridge: false`). Both native and bridged
client video require the Responses endpoint capability. Group, key,
account, model mapping and pricing rules still apply. Each request is accounted
for normally. The bridge does not select a paid provider or attach a new model.
An explicitly disabled account gets the original protocol, so avoid mixing in unverified
providers. `execution: server`, hosted files and audio `file_id` are not
implemented by this bridge. Inline user `input_audio` uses the existing path.

## Clients

POST the following JSON to `/responses` or `/v1/responses` with your usual
authorization. Use a distinct opaque `video_id` for every local clip; do not send
a path or a video URL. An ID without a decoder is insufficient.

```json
{
  "model": "gpt-6.3-astra",
  "stream": true,
  "store": false,
  "parallel_tool_calls": false,
  "instructions": "Answer using the supplied media.",
  "include": ["reasoning.encrypted_content"],
  "tools": [{"type":"video_read","execution":"client"}],
  "input": [{"role":"user","content":[
    {"type":"input_video_reference","execution":"client","video_id":"clipA"},
    {"type":"input_text","text":"What changes in the picture and the sound?"}
  ]}]
}
```

1. Use the completed `response.output` (for SSE: `response.completed.response.output`) **once**. Append every item in order, including encrypted reasoning, to `input`. Do not append the same items from `response.output_item.done`. A tool-only round is valid. Stop on failure, interruption or incomplete responses.
2. For each `video_metadata_call`, return a `video_metadata_call_output` with `execution:"client"`, the exact `call_id` and an `output` object containing `duration_seconds`, `width`, `height`, `source_fps` and `has_audio`.
3. For each completed `video_read_call`, resolve the requested `video_id` locally. Read `[start_seconds,end_seconds)` in source time. If `modalities` includes `frames`, honor `frames.fps`, apply `frames.crop` (`x,y,width,height` in displayed source pixels from top left) before `frames.size` (`width,height`). Preserve `compression` on replay; it is not JPEG quality. If `audio` is requested, supply the original sound for this interval when present. Never fabricate a missing track.
4. Return a `video_read_call_output` with `execution:"client"`, `status:"completed"`, the matching `call_id` and `output`. Use `output.frames[]` with `timestamp_seconds` and `image_url` (inline JPEG), and/or `output.audio` with `start_seconds` and `audio_url` (inline WAV). All times are absolute source seconds, including for revisits. A read diagnostic may be returned as a string. Append all paired outputs in order, not inside a user message.
5. Submit the expanded history with the same model and tools until there are no outstanding calls. The model chooses the order, time, region and sampling density. Repeated reads grow the request body and can incur additional tokens. Use stateless HTTP, not `previous_response_id`, `conversation`, WebSocket or compaction. Standard non-streaming JSON (`stream:false`) is also supported.

Reference decoder: [OpenAI Python client-side video example](https://github.com/openai/openai-python/tree/ecdc740dbc/examples/responses/client_side_video_understanding). Design references: [Magpie #10080](https://github.com/yetone/magpie/issues/10080) and [Sub #9386](https://github.com/Wei-Shaw/sub2api/pull/9386).
