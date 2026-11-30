---
owner: @SivanCola
backup: @esengine
status: active
reviewed: 2026-11-30
---

# Spec: `reasonix tui --attach` (drive a runtime of a running serve hub)

Status: draft for owner review. Branch: reasonixia-v2 (based on v2.61.0).

## Why
A headless `reasonix serve` keeps an agent session alive around the clock and
receives work through `/inbox/items`, for example from a chat bridge.

Today the terminal UI cannot drive that same session: `reasonix tui` always
builds its own kernel and an in-process hub.

In 2.x the TUI already reaches its kernel only through the hub's HTTP routes
(`tui.Client{HTTP, Base}` over `hub.InProcessClient()`), so pointing it at a
real hub is a small change.

## Behaviour
1. `reasonix tui --attach <url>` skips local kernel assembly entirely. It builds
   `tui.Client{HTTP: <authenticated client>, Base: <url>/rt/<id>}` and calls
   `tui.Run` with `Restore: true` so the existing conversation is drawn from
   `/history`.
2. Credentials: `--token-file <path>` (preferred) or `REASONIX_ATTACH_TOKEN`.
   The token never appears in argv. Every request carries
   `Authorization: Bearer <token>` (the hub's `presentsLaunchToken` path).
3. Runtime choice, from `GET /runtimes`:
   - `--runtime <id>` picks that runtime, or fails if absent;
   - otherwise the runtime whose workspace root equals the current directory's
     workspace root;
   - otherwise, if exactly one runtime is open, that one;
   - otherwise fail and list the candidates (id, root, model).
4. Quitting the TUI detaches only. It never calls `POST /runtimes/{id}/close`;
   the runtime and its inbox keep running.
5. Transport safety: plain `http://` is accepted only for a loopback host.
   Any other host requires `https://`.
6. Turns started by other clients (inbox items, a web page) appear live through
   the runtime's `/events` stream, which the TUI already consumes.
7. A submit while another turn runs gets the kernel's `busy.session_running`
   refusal, which the TUI already handles (`CodeSessionBusy`). Queued input goes
   through `/inbox/items` as the TUI already does.
8. Flags that only make sense for a local kernel (`--model`, `--resume`,
   `--continue`, `--copy`, permission and preset flags) are rejected together
   with `--attach`, with a message naming the conflicting flag.

## Tests (written first)
- Runtime selection: by id, by workspace root, single runtime, ambiguous list,
  missing id.
- Token: read from file (trimmed), from env, file wins over env, empty token is
  an error; the bearer header is set on every request, including the SSE stream.
- Transport: `http://127.0.0.1` and `http://[::1]` accepted; `http://host`
  refused; `https://host` accepted.
- Integration: an `httptest` server wrapping a real hub with token auth and one
  opened runtime; the attach client lists runtimes, reads `/history` and posts
  to `/inbox/items`; without the token the hub refuses.
- Detach: quitting does not close the runtime (runtime still listed after).
- Flag conflicts: each local-only flag with `--attach` is refused.

## Out of scope
- Pairing a remote device, multi-pane hubs, and the Studio web page.
- Any change to kernel or hub behaviour; this is a frontend-only addition.

## Open questions to verify during implementation
- Whether any TUI call uses a hub-level route outside `Base` (for example
  session listing); such calls must use the hub root, not `/rt/<id>`.
- Whether the hub's `mutationGate` and CSRF checks accept bearer-authenticated
  non-browser clients for every state-changing route the TUI uses.
