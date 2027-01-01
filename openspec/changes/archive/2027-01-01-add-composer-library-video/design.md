## Decisions
- Keep a separate video-only, single-selection picker. A mixed picker would change the single-photo markup contract. Keep existing automation IDs independent of display order.
- Protect photo and video reads with the same synchronous guard. Reject stale completions after a draft switch, including switching away and back. Keep the existing transition from an unbound pane to its first session.
- Accept local file/content URIs, normalize missing media metadata and reject malformed results. Limit known sizes to 30,000,000 bytes to leave multipart overhead under the server cap. Unknown sizes still go through server enforcement.
- Give iOS movie copies unique temporary paths, retain the display name, and handle provider and copy failures before creating an asset. Use the system picker without requesting additional library access.
- Stage a regular file. Existing send, progress, permission and retry logic owns the upload. Never put a local device URI in a prompt. The agent may use cloud tools after receiving the path. No capability inference from a successful upload.

## Trade-offs
System selection can take time for a cloud-backed movie. This version does not transcode or trim. No recording or background transfers. Unsupported readers may only see a file path.
