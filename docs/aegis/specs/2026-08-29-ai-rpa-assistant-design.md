# AI-Assisted RPA Workflow Design

Date: `2026-08-29`; multimodal addendum `2026-09-01`
Status: `approved; Plans 1-5 verified; Plan 6 implemented pending Gate 6; multimodal conversation addendum approved pending implementation`
Architecture review required: `yes`
TDD route: `off; proportional verification remains required`

## 1. Decision Summary

Trace Browser will add a page-aware AI assistant inside the existing RPA
Designer. A user opens a real page, states an outcome, reviews the assistant's
task interpretation, and receives a validated `WorkflowPatch`. The user must
apply the patch and explicitly start a trial run. If the run fails, the
assistant may propose a bounded repair patch using sanitized failure evidence.

The selected architecture is a constrained workflow-patch pipeline. The model
does not directly control the browser, does not generate unsupported node types,
and does not become a second execution engine.

## 2. Approved Product Decisions

1. The first-release primary experience is page-collaborative generation.
2. Redacted page information may be sent to a user-configured cloud model.
3. Users bring their own API key and model endpoint.
4. The first release covers generation, validation, user-confirmed trial runs,
   and bounded repair.
5. The acceptance focus is general web automation rather than a single vertical.
6. The UI uses a contextual right-side assistant in the workflow workspace.
7. AI model settings support endpoint discovery, model discovery, OpenAI
   Responses API, and OpenAI Chat Completions compatible services.
8. Screenshot and image policy has three values: `ask`, `always`, and `never`.
9. `always` automatically authorizes the current page screenshot for Assistant
   Generate and bounded AI repair; it never automatically sends uploaded or
   historical images that were not selected for the request.
10. Assistant conversation supports text plus multiple images from upload,
    clipboard paste, current-page capture, and prior messages in the same
    retained session.
11. Retained image references survive application restart and follow the same
    retention, clear-history, and downgrade-purge lifecycle as the session.
12. Authorized attachments are encrypted in the backup-excluded local-private
    store. There is no plaintext, frontend-storage, backup, or cloud fallback.

## 3. Goals

- Convert a natural-language page task into an inspectable, editable, and valid
  native RPA workflow.
- Ground page interactions in locally observed elements rather than invented
  selectors.
- Reuse the existing node catalog, templates, element picker, recorder,
  undo/redo, versions, run history, and Go/CDP Runner.
- Provide deterministic validation and risk approval before execution.
- Produce enough local evidence to explain generation, application, execution,
  and repair without retaining raw sensitive page data.
- Support common OpenAI-compatible BYOK services without requiring users to
  know the exact endpoint path.

## 4. Non-goals

- Direct model-to-browser tool execution.
- Fully autonomous multi-page exploration in the first release.
- Model-generated JavaScript or other uncontrolled scripts.
- Platform-managed model accounts, quotas, payment, or billing.
- Multiple saved provider profiles in the first release.
- Sending raw DOM, screenshots, credentials, cookies, or browser storage by
  default.
- Replacing the current workflow format or Runner.
- Building a general-purpose AI framework before another real consumer exists.

## 5. User Journey

### 5.1 Configure A Model

1. The user opens System Settings and enters an AI service URL and API key.
2. The user may enter a domain, API base path, `/v1`, a full Responses endpoint,
   a full Chat Completions endpoint, or a models endpoint.
3. The application performs bounded same-origin endpoint discovery and fetches
   available models.
4. The user selects a model or enters a model identifier manually.
5. A connection test verifies authentication, selected-model access, protocol,
   streaming, and structured output capability.
6. The application stores provider metadata locally and places the key in the
   operating-system credential store.

### 5.2 Generate A Workflow

1. The user opens or creates a workflow, selects a browser profile, and opens a
   target page.
2. The user opens the AI assistant and describes the desired outcome.
3. The assistant captures a redacted page context and shows the included context
   categories.
4. The assistant states its understanding of the start state, operations,
   inputs, expected output, and stop condition.
5. The assistant asks no more than two rounds of blocking clarification.
6. The model returns a structured workflow patch.
7. The backend validates and risk-classifies the patch.
8. The Designer shows ghost nodes, changed nodes, removed edges, unresolved
   elements, validation findings, and risk actions.
9. The user applies or rejects the draft. Applying enters the existing
   definition history but does not save or run automatically.

### 5.3 Trial And Repair

1. The user starts a trial run through the existing Designer runner.
2. Preflight checks context freshness, workflow hash, element grounding,
   profile binding, and risk approvals.
3. The existing Runner streams node-level progress and evidence.
4. On failure, the user may ask AI to diagnose the failed node.
5. The assistant receives only the failed node, necessary neighboring nodes,
   sanitized logs, a refreshed page summary, and any separately approved image.
6. A repair patch is limited to the failed scope and requires another user
   application action.
7. The default repair verification reruns from workflow start. Rerun from the
   failed node is offered only when the backend marks the patch resume-safe. At
   most two AI repair rounds are allowed before the workflow returns to manual
   picking or editing.

### 5.4 Multimodal Conversation

1. The user may send text with uploaded, pasted, current-page, or referenced
   historical images in one Assistant turn.
2. The conversation renders image thumbnails as named attachments. A later turn
   may explicitly select any retained attachment in the same session.
3. A normal conversation turn may explain or refine the intended workflow but
   cannot mutate the workflow or execute the browser. `Generate`/`Modify` and
   `Repair` remain explicit request kinds with their existing validation and
   admission contracts.
4. Provider context contains bounded recent text plus only images selected for
   the current request. Historical images are never included merely because
   they exist in the session.
5. When retention is enabled, the encrypted conversation and attachment
   references can be reopened after restart. When retention is disabled, the
   same UI operates memory-only and is cleared on process exit.

## 6. User Interface Design

### 6.1 Assistant Workspace

- Add an icon button with tooltip to the workflow toolbar.
- Open a resizable right-side dock inside the workflow workspace.
- Use a stable width of 380-420px on wide windows and an overlay panel on narrow
  windows so the canvas does not become unusable.
- Offer three contextual modes: `create workflow`, `modify selected nodes`, and
  `repair failed step`.
- Show current page, selected graph, recent failure, and screenshot authorization
  as explicit context attachments.
- Add a message composer with upload and clipboard-paste support, selected-image
  chips, a current-session attachment browser, and explicit historical-image
  selection.
- Keep conversation, Generate/Modify, and Repair visually distinct so a normal
  message cannot be mistaken for a workflow mutation or execution command.
- Stream generation status without changing canvas state.
- Display draft changes both as canvas ghosts and as a compact patch list.
- Keep `Apply draft`, `Discard`, `Trial run`, `Cancel`, and `Repair` as explicit
  commands.

### 6.2 AI Settings

Add an application-level AI Model section to `/settings`. The assistant links
to this section when no model is configured and preserves a return route.

Fields and controls:

- Service URL.
- Masked API key with replace and delete actions.
- Protocol mode: automatic, Responses API, or Chat Completions.
- Searchable model selector with manual model input.
- Fetch models action.
- Test connection action.
- Advanced resolved-endpoint display and manual endpoint override.
- Context policy controls for `每次询问`, `始终允许`, and `从不允许` image
  authorization plus conversation retention.

Policy behavior is explicit:

- `ask`: a page screenshot requires the per-request UI control; uploading,
  pasting, or selecting a historical image is itself explicit authorization for
  that request.
- `always`: Generate and Repair automatically include the current page
  screenshot when available. Uploaded and historical images still require
  explicit selection.
- `never`: image upload, paste, historical selection, and page screenshot send
  are disabled. Existing retained attachments are not deleted by this policy
  change and remain governed by retention/clear-history.

The frontend never receives the stored key. Saving without a replacement key
must preserve the current credential.

### 6.3 Required UI States

- Unconfigured provider.
- Endpoint discovery in progress, partial discovery, success, and failure.
- Model list loading, empty, stale, and manually entered.
- Connection test success and typed failure.
- Page context unavailable, capturing, stale, and ready.
- Clarification required.
- Generating, streaming, cancelled, malformed output, and policy rejection.
- Patch ready, stale workflow, validation warning, and validation failure.
- Waiting for risk approval, running, paused, failed, repairing, and successful.
- Secret store locked, denied, unavailable, memory-only, and key missing after
  restart, each with an explicit retry, unlock, re-enter, or remove action.

## 7. Architecture

```text
System Settings
  -> Provider Settings + Secret Store
  -> Endpoint Discovery / Model Discovery

RPA Designer Assistant
  -> typed binary IPC
  -> RPA Assistant Orchestrator
       -> CDP Page Context Collector
       -> Redactor and Context Policy
       -> Node Catalog and Template Retriever
       -> OpenAI-Compatible Provider
            -> Responses Adapter
            -> Chat Completions Adapter
       -> WorkflowPatch Validator
       -> Risk Policy
  -> validated patch event stream
  -> Canvas Diff Preview
  -> Existing Definition History
  -> Existing Go/CDP Runner
  -> Sanitized Failure Evidence
  -> Bounded Repair Patch
```

### 7.1 Canonical Owners

| Surface | Canonical owner |
| --- | --- |
| Supported nodes, fields, defaults, ports, runtime semantics | versioned RPA Node Catalog |
| AI task and repair orchestration | backend RPA Assistant package |
| Provider discovery and inference | OpenAI-compatible provider adapter |
| Page observation | existing Designer CDP session plus context collector |
| Patch admission | backend WorkflowPatch Validator |
| Execution | existing Go/CDP Runner |
| Diff interaction | Designer assistant and canvas integration |
| Provider key | operating-system credential store |
| Provider metadata and AI session audit | backup-excluded local-private assistant store |
| Conversation messages and encrypted image attachments | backup-excluded local-private Assistant session/attachment store |
| Per-request outbound image authority | backend Image Authorization service |

### 7.2 Dependency Direction

- UI depends on typed assistant client contracts, not provider-specific APIs.
- Orchestrator depends on small `Provider`, `ContextCollector`, `Catalog`,
  `Validator`, `RiskPolicy`, and `SessionStore` interfaces.
- Provider adapters do not know Designer state or Runner internals.
- Validator consumes the canonical catalog and workflow schemas.
- Runner remains independent from all AI provider and conversation code.
- The App and IPC files perform wiring only.

### 7.3 Source Boundaries

New responsibilities must not be implemented directly inside
`RpaDesignerPage.tsx` or `app_rpa_designer.go`. Those files may receive only
wiring needed to connect extracted components and services.

The implementation plan should establish focused owners for:

- frontend assistant panel and state;
- frontend AI settings section;
- extracted RPA node catalog and schema export;
- backend provider settings and endpoint discovery;
- backend page context and redaction;
- backend patch contracts, validation, risk, and orchestration;
- backend encrypted attachment storage and per-request image authorization;
- IPC request, response, and streaming event codecs.

### 7.4 Canonical Node Catalog

The canonical data contract is a complete, versioned
`shared/rpa/node-catalog.v1.json`, not an AI-only subset. It covers all current
59 node types, defaults, declared fields, serializable visibility conditions,
output ports, Runner handler identity, runtime state keys, risk class, selector
binding fields, and AI eligibility.

The frontend may maintain a view registry for icons and custom React editors,
but that registry cannot redefine catalog defaults or field contracts. The Go
runtime maintains a handler registry that is checked against the catalog. A
field with a non-serializable custom visibility rule is marked `aiWritable:
false` until its rule becomes declarative.

AI retrieval uses a filtered view of the complete catalog. The current inline
schema-export owner retires only after all current node manifests are
semantically equivalent, frontend editing consumes the extracted catalog, and
catalog-to-Runner conformance tests pass.

## 8. Provider Configuration And Discovery

### 8.1 Accepted Input

The Service URL may be any of:

- `https://provider.example`;
- `https://provider.example/v1`;
- `https://provider.example/custom/openai/v1`;
- a full `/responses`, `/chat/completions`, or `/models` endpoint;
- an HTTP localhost or private-network endpoint intentionally supplied by the
  user.

Only `http` and `https` are accepted. Credentials embedded in URLs are rejected.

### 8.2 Bounded Discovery Algorithm

Normalize away query, fragment, duplicate slashes, and a recognized endpoint
suffix while preserving the scheme, exact origin, and nonstandard path prefix.
Every models candidate carries the API root from which it was derived. Build a
deduplicated candidate list in this order:

1. If the input is a full models endpoint, use it first.
2. Append `/models` to the recognized or inferred API root.
3. If that root does not end in `/v1`, append `/v1/models` to it.
4. Request `<inferred-root>/openapi.json` without an authorization header and
   accept only declared models, Responses, and Chat Completions paths.
5. Repeat steps 2 and 3 for the direct parent path, then for one additional
   parent path.
6. Truncate the deduplicated list after six HTTP attempts.

Every request and redirect hop consumes one attempt. Automatic redirects are
disabled; an exact-origin `Location` may be inserted as the next candidate, but
cross-origin redirects are rejected. Authorization is sent only to exact-origin
models and inference endpoint candidates, never to OpenAPI discovery. Each
probe has a 3-second connect timeout, a 5-second total timeout, and a 1MB body
limit; OpenAPI has a 2MB body limit. The full discovery operation has a
15-second deadline.

Plain HTTP is allowed only for loopback/private-network endpoints after a
visible warning. Discovery does not crawl HTML, scan unrelated paths, preserve
URL credentials, or continue after the request budget is exhausted.

The resolved configuration stores exact `modelsURL`, `responsesURL`, and
`chatCompletionsURL` values. Manual endpoint overrides take precedence until the
user asks to rediscover.

When a models endpoint succeeds, derive `<api-root>/responses` and
`<api-root>/chat/completions`. A recognized full endpoint supplied by the user
is preserved exactly. Same-origin OpenAPI paths override derived paths. When
models discovery is unavailable and the user enters a model manually, the
connection test uses the normalized input root and the same derivation rules.
The explicit capability test verifies each candidate inference URL before it is
saved as available.

### 8.3 Protocol Selection

- Automatic mode prefers Responses when the selected model passes a structured
  capability test.
- It switches to Chat Completions only for deterministic endpoint-not-supported
  or model-not-supported results.
- Authentication, rate limiting, timeout, cancellation, and server errors do
  not trigger protocol switching or duplicate requests.
- Capability results are cached by service and model and invalidated after URL,
  key, model, or explicit refresh changes.

### 8.4 Protocol Contract And Structured Output

| Capability | Responses API | Chat Completions |
| --- | --- | --- |
| Endpoint | resolved `responsesURL` | resolved `chatCompletionsURL` |
| Input | `model`, instructions, input messages | `model`, system/user messages |
| Preferred structure | JSON Schema text format | JSON Schema response format |
| Secondary structure | one workflow-patch function tool | one workflow-patch function tool |
| Streaming | response/output/tool argument events | content/tool-call deltas and finish reason |
| Usage | completed response usage | final stream chunk or response usage |

Both adapters normalize to `started`, `text_delta`, `tool_arguments_delta`,
`usage`, `completed`, `failed`, and `cancelled` events. Every event carries
schema version, request/session IDs, a strictly increasing sequence number, and
event-specific payload. Exactly one terminal event is allowed. Usage is
optional and final; late or out-of-order events are ignored after recording a
diagnostic. Multiple choices or multiple workflow-patch tool calls are rejected.
Tool arguments are buffered and schema-validated only at completion; partial
arguments are never applied.

Payloads are versioned and bounded: `started` carries provider/model/protocol;
text and tool deltas carry one string delta and tool call ID where applicable;
`usage` carries optional input/output/total token counts; `completed` carries
finish reason and structured-output mode; `failed` carries a typed code,
retriable flag, and sanitized message; `cancelled` carries the cancellation
stage. Provider inference has a 30-second idle timeout and 120-second total
timeout unless the user cancels sooner. SSE EOF without a valid terminal result
is a failure.

Capability order is:

1. JSON Schema structured output.
2. A single tool call named for submitting a workflow patch.
3. Text-only mode.

Text-only providers may explain a workflow but cannot produce an apply-enabled
patch. There is no permissive JSON scraping fallback for executable content.

Automatic protocol selection occurs only during the user-visible connection
test. An endpoint is classified unsupported only for HTTP 404, 405, or 501, or
a structured provider code in the maintained unsupported-endpoint/model
allowlist. The versioned allowlist is owned by the provider adapter and covered
by tests. Generic 400 responses are not sufficient. Every potentially billed
capability attempt is shown in the result.

Generation uses the cached selected protocol and never switches protocol after
request bytes are sent or response bytes are received. The one allowed schema-
correction request is a new, visible model operation on the same protocol, not a
transport retry or fallback.

### 8.5 Model Discovery

- Fetch models through the resolved models endpoint.
- Keep the current selection when refreshing.
- Allow manual model identifiers when the service does not expose a model list.
- Do not automatically select an arbitrary first model.
- Surface stale cached results and the last successful discovery time.

### 8.6 Multimodal Provider Contract

The internal Provider request uses an ordered `Images []ImageAttachment`
collection. The old single-image field retires after all generation, repair,
Responses, Chat Completions, mock-provider, and benchmark consumers migrate; no
dual image owner or fallback remains.

For each user turn, both provider adapters emit one ordered user-content array
containing the text and selected images. Images are normalized before provider
use to PNG or JPEG, at most 2048x2048 and 2 MiB each. A request accepts at most
four images and a retained session at most 64 MiB of ciphertext. Browser-
decodable upload and clipboard formats are accepted; animation is flattened to
its first frame with a visible UI note. Invalid, oversized, corrupt, or policy-
blocked images fail before provider bytes are sent.

The backend, not the WebView, loads and decrypts attachment bytes after
validating the session, attachment IDs, request ID, policy, expiry, and
authorization. Provider adapters receive bytes only for the active operation
and must release them after invocation.

## 9. Page Context And Element Grounding

### 9.1 PageContextSnapshot

A snapshot contains:

- snapshot ID, profile ID, target ID, URL, title, timestamp, and DOM signature;
- bounded visible-text summary;
- interactive elements with local `ElementRef` values;
- tag, role, accessible name, state, and allowlisted attributes;
- locally generated selector candidates and stability scores;
- iframe and Shadow DOM paths;
- viewport and bounding rectangle information when needed;
- data classification and redaction counts;
- optional screenshot metadata without embedding the image unless authorized.

The default serialized outbound context must not exceed 50KB. Collection should
prefer semantic and interactive content over complete markup.

### 9.2 ElementRef Rules

- The model references an element by snapshot-scoped `ElementRef`.
- During backend patch admission, the local resolver converts that reference
  into the node type's native selector fields, selected candidate bundle,
  frame/shadow path, selector action, and a versioned `selectorBinding` record.
- The persisted `selectorBinding` contains no `ElementRef` or raw page snapshot.
  It stores source, page-origin/path pattern, selected and fallback selectors,
  frame/shadow paths, capture time, and a semantic fingerprint made from
  allowlisted tag/role/stable-attribute data and hashes of normalized names.
- A reference is invalid after navigation, target change, or material DOM
  signature change.
- Before patch application and trial run, references are revalidated against the
  current page.
- Unresolved interactions remain explicit requirements and cannot be converted
  into placeholder selectors.
- AI-authored raw CSS/XPath is not eligible for automatic application. A user
  may still enter or edit a selector manually through existing tools.
- A manual element pick resolves the requirement through the same native field
  and `selectorBinding` contract with source `user-pick`; it does not depend on
  AI conversation retention.

An apply-enabled patch has no unresolved required `ElementRef`. After
resolution, a saved workflow is self-contained and runs through its native
selector fields without the original snapshot or assistant session.

The versioned DOM signature hashes target ID, canonical origin/path, frame-tree
shape, and the ordered set of interactive fingerprints. A fingerprint uses tag,
role, stable allowlisted attributes, coarse DOM ancestry, and hashed normalized
accessible name; it excludes values, timestamps, random IDs, transient class
tokens, and dynamic counters. Navigation, target/frame replacement, loss of a
required element, more than 30% interactive-set change, or a required binding
match below `0.85` is material. A selector must produce a unique preferred match
or a single semantic best match without a near-equal competitor. Ambiguous or
below-threshold matches fail closed and require recapture or manual picking.

Matching formula version 1 weights selector uniqueness/stability `0.35`, stable
attribute agreement `0.25`, tag/role agreement `0.15`, normalized accessible-
name hash agreement `0.15`, and frame/coarse-path agreement `0.10`. A frame or
target mismatch is an immediate failure. The best candidate must score at least
`0.85` and exceed the second candidate by at least `0.10`. Formula and thresholds
are catalog-versioned and fixture-tested before change.

### 9.3 Prompt-Injection Isolation

Page text is wrapped and labeled as untrusted observed data. It cannot alter
system rules, request credentials, expand provider permissions, change risk
policy, or create a direct action. Model output still passes the complete local
validator, so successful prompt injection cannot become execution authority.

## 10. Workflow Generation Contract

### 10.0 Conversation Turns

Assistant sessions contain ordered user and assistant turns. A user turn has a
request kind (`chat`, `generate`, or `modify`), text, and zero to four explicit
attachment references. Repair remains a separately scoped request in the same
session. A normal `chat` response is text-only and cannot create an admission,
mutate the workflow, issue a run permit, or execute the Runner.

The orchestrator builds bounded context from recent conversation text and a
locally generated summary. Only current-turn attachment references are loaded
as image bytes; older images appear to the Provider only when selected again.
Within UI/history, attachments use stable session-local labels such as
`Image 1`; model text may cite those labels, but Provider-visible content never
contains filesystem paths, encryption locators, or attachment-store keys.

### 10.1 Task Understanding

Before generation, the assistant forms a task specification containing:

- user outcome;
- expected starting page and state;
- required inputs;
- ordered operations;
- expected outputs;
- stop condition;
- explicit constraints and prohibited effects.

Only blocking ambiguity is clarified, with a maximum of two clarification
rounds in the normal generation flow.

### 10.2 Capability Retrieval

The orchestrator retrieves only node schemas and templates relevant to the task.
The initial retrieval uses deterministic intent categories and may be reranked
locally. The complete 59-node catalog is not sent by default.

### 10.3 WorkflowPatch

`WorkflowPatch` is a versioned, discriminated operation list. Every operation
has `opId`, `kind`, and operation-specific preconditions. Allowed kinds are:

- `addNode`: model-supplied `clientRef`, node type, label, config, and position
  hint. The backend allocates the final node ID and maps all client references.
- `updateNode`: node ID, expected node hash, and set/unset changes restricted to
  `/label` and catalog-declared `/config/...` paths. Node ID and type are not
  writable.
- `moveNode`: node ID, expected position, and finite x/y coordinates.
- `removeNode`: node ID, expected node hash, and the complete expected incident
  edge ID set. Deletion never silently cascades unknown edges.
- `addEdge`: client reference, source/target existing IDs or new-node client
  references, declared output port, condition, and path settings.
- `updateEdge`: edge ID, expected edge hash, and changes to declared writable
  edge fields. Edge identity is not writable.
- `removeEdge`: edge ID and expected edge hash.
- `setVariable` and `removeVariable`: variable name, expected prior-value hash,
  and value where applicable. Reserved runtime keys are not writable.

Each patch includes:

- patch and session identifiers;
- schema and catalog versions;
- `baseDefinitionHash`;
- operation list;
- operation rationale;
- referenced `ElementRef` values;
- unresolved requirements;
- risk summary;
- model and provider metadata;
- generation timestamp.

Element targets are not a flat reference list. The patch carries typed
`elementAssignments`, each containing operation ID, existing node ID or new-node
client reference, catalog-declared config path, `ElementRef`, binding role, and
required flag. Multiple selector fields on one node require separate
assignments. Admission rejects unassigned required selector paths, duplicate
assignments, node/path incompatibility, and non-AI-writable paths.

A patch cannot replace the entire definition as an opaque JSON blob.

### 10.4 Hashing, Ordering, And Atomicity

- Canonical JSON uses RFC 8785 JSON Canonicalization Scheme and SHA-256 hex.
- `definitionHash` covers the complete normalized definition, including layout,
  labels, and edge display fields. It is the patch conflict precondition.
- `executionHash` covers every field currently read by the Runner: node
  IDs/types/config, executable edge fields, variables, runtime-affecting
  settings, and any edge label/description/path field that still affects branch
  selection. It excludes only fields proven presentation-only, including node
  coordinates. A later refactor may remove edge display fields from the hash
  only after Runner-read conformance proves they no longer affect execution.
- Current workflow-envelope `settings` contain template/import metadata only
  (`template*`, `automaImport*`) and are excluded from `executionHash`. Adding a
  Runner-read workflow setting requires updating the execution projection and
  its conformance/golden tests before release.
- Trial permits bind `executionHash`, so layout-only movement does not invalidate
  permission; semantic changes do.

Before applying, the backend preallocates IDs for all `addNode` and `addEdge`
client references, verifies every precondition, and applies operations in their
declared order to a deep clone. Any operation or final validation failure
rejects the complete patch. No partial graph or history entry is produced. The
backend returns the final ID map, normalized definition, hashes, and validation
report; the frontend does not independently reinterpret operations.

Node precondition hashes cover the complete normalized node object. Edge hashes
cover the complete normalized edge object. Prior-value hashes use canonical JSON
for the value and a fixed `absent` sentinel when no value exists.

An assistant patch is limited to 256KB, 200 operations, 100 added nodes, 200
added edges, JSON depth 16, and 16KB per generated string value. The resulting
graph cannot exceed the greater of the current node count or 500 nodes; an
already larger graph cannot grow through AI. Provider output is limited to
16,000 output tokens and 2MB of cumulative streamed payload.

### 10.5 Preview Admission And Commit

Generation produces a backend `PatchAdmission` with an opaque admission ID,
canonical patch, preview validation report, preallocated ID map, base hashes,
snapshot/ElementRef bindings, and expiry. The frontend renders only this
admission and does not reconstruct a patch from model text.

`CommitWorkflowPatch` consumes the admission ID and current definition. The
backend rechecks the complete base hash, page/target freshness, every required
element assignment, policy, and final graph validation while preserving the
previewed ID map. Success atomically consumes the admission and returns the
final normalized definition, hashes, and report. Only then does the frontend
create one existing definition-history entry. Expired, stale, failed, or already
consumed admissions cannot change frontend state.

An admission is memory-only, expires ten minutes after generation, and is
revoked on discard, workflow/session close, provider change, or application
restart. Commit, expiry, and revoke use one atomic state transition; exactly one
can win, and concurrent losers receive an already-consumed or revoked result.

## 11. Validation Pipeline

The backend validates in this order:

1. Envelope and JSON Schema.
2. Catalog and workflow schema versions.
3. Base definition hash and patch operation targets.
4. Node type allowlist and per-node field types, defaults, required fields, and
   visibility rules.
5. Unique IDs, valid edge endpoints, supported output ports, entry reachability,
   branch completeness, and bounded loop structure.
6. Variable definitions, references, reserved runtime keys, and secret-flow
   policy.
7. ElementRef validity, selector resolution, frame/shadow paths, and snapshot
   freshness.
8. Prohibited node and configuration policy.
9. Risk classification and required approvals.
10. Trial-run readiness.

The result is a `ValidationReport` with errors, warnings, required user actions,
and deterministic locations. Unknown node types are rejected. Existing unknown
type normalization must not run on AI patch input.

For strict AI admission, port cardinality is catalog-declared. Every newly added
node is reachable from a catalog-valid entry. Reachable condition, element, and
loop controllers require their declared true and false/exit branches. A generated
cycle is valid only when its strongly connected component contains exactly one
catalog-declared loop controller, every back edge targets that controller, no
edge enters the loop body except through the controller, and a false/exit path
leaves the component. Strict AI graphs allow at most 16 loop controllers and 100
nodes per loop component, while the existing 200 executed-step runtime ceiling
remains unchanged. These strict rules do not retroactively reject legacy manual
workflows.

## 12. Risk And Execution Policy

### 12.1 Risk Classes

- Low: read, wait, extract, condition, data transform, and bounded navigation.
- Medium: click, input, download, tab switching, and non-final form interaction.
- High: final form submission, upload, external HTTP/Webhook, notification, and
  instance close.
- Prohibited for AI generation in the first release: arbitrary JavaScript,
  cookie or browser-data clearing, instance reset, credential access, and
  bypassing CAPTCHA or security controls.

The backend Risk Policy is the canonical classification owner. The Node Catalog
provides a minimum risk floor and declarative rules over node type, configuration
values, resolved element role/type/name class, target origin, and effect. For
example, a form submit action, click on a submit/purchase/delete semantic target,
file upload, external request, or `close-tab` configured for an instance cannot
remain an ordinary medium click. Ambiguous final-submission or destructive
semantics fail conservatively to high risk. Model rationale may raise a risk
recommendation but can never lower the backend result. Each risk action ID is a
deterministic hash of node ID, effect class, target origin, and relevant
configuration projection, including binding role/config path and action ordinal
for nodes with multiple independently executable effects.

### 12.2 Approval

- The patch preview shows every medium, high, and prohibited finding.
- All interactive Designer runs are preflighted by the backend regardless of
  whether their definition was created manually or with AI.
- When high-risk actions exist, the backend issues a one-use `TrialPermit` only
  after explicit confirmation. It contains a random permit ID, workflow ID,
  backend-computed execution hash, profile ID, run mode/start node, sorted risk
  action IDs, issue/expiry time, and consumed state.
- A permit expires after five minutes, is consumed atomically before browser
  session startup, and cannot be reused after cancellation or failure.
- Any semantic workflow change invalidates the permit. Layout-only changes do
  not change the execution hash.
- Prohibited generated nodes cannot be approved; the user must configure an
  existing manual node outside the AI patch.

### 12.3 Execution

The assistant does not add an executor. Trial runs use the existing
`RpaDesignerRun` path, cancellation, pause/resume, run-from-node, events, logs,
and history. The backend computes risk from the submitted definition and
validates a required permit inside `RpaDesignerRun` before starting the CDP
session. A direct IPC caller cannot bypass the permit requirement.

Existing saved task and scheduled execution remain unchanged because creating,
enabling, and scheduling them is a separate explicit authorization lifecycle.
The first-release assistant cannot create or enable a task/plan. Existing
interactive low/medium-risk Designer runs remain one-click operations; existing
interactive high-risk runs gain the same confirmation gate as AI-assisted runs.

## 13. Repair Contract

A repair request includes:

- failed run, step, node, and workflow identifiers;
- current workflow hash;
- backend-issued immutable `RepairScope`;
- sanitized input, output, error category, duration, and page URL;
- refreshed page snapshot;
- optional user-authorized screenshot;
- previous repair attempts and rejection reasons.

The backend derives `RepairScope` from the failed step. It contains the exact
allowed node IDs, edge IDs, new-node attachment boundaries, operation kinds,
and writable field paths. The failed node is always in scope. Immediate
predecessors/successors enter scope only when the failure category supports a
wait, condition, or edge repair. Variable changes, unrelated deletion, workflow
settings, and nodes beyond one graph hop are excluded unless the user exits
repair mode and starts a normal modification request.

Patch admission enforces the scope. Two model-assisted repair rounds are
allowed per backend-owned `failureChainId`; the attempt counter is maintained in
short-lived local-private repair state even when conversation retention is off.
The chain is keyed by failed run and step, survives application restart, expires
after 24 hours, and is purged with repair state. Restart never resets the two-
attempt limit for an unexpired chain.

An attempt is reserved transactionally immediately before the Provider request.
Cancellation, timeout, or process failure after reservation consumes that
attempt; failures before reservation do not. Manual selector repair consumes no
AI attempt. Disabling retention or clearing assistant conversation history does
not delete or reset an unexpired failure-chain counter.

After a repair, the default is a fresh run from workflow start. Resume from the
failed node is allowed only when the Validator classifies the patch
`resume-safe`: changes are limited to selector binding, wait timing, or another
declared non-output/non-control-flow field, and the checkpoint's pre-node state,
page target, and unchanged-node hashes still match. Otherwise the old resume
context is rejected as stale.

## 14. Data Security And Privacy

### 14.1 Never Sent

- API keys and provider secrets.
- Password, token, secret, or one-time-code input values.
- Cookies, LocalStorage, SessionStorage, request headers, and account pools.
- Browser fingerprint details and local absolute paths.
- Unbounded tables, credentials, page HTML, or runtime storage.

### 14.2 Redacted By Default

- URL query and fragment data.
- Email addresses, phone numbers, account identifiers, and order identifiers.
- Visible page text, node input/output, and error logs.

### 14.3 Per-request Authorization

- Screenshots.
- Uploaded, pasted, and historically referenced images.
- Long text or HTML excerpts.
- File names or file content.

The UI exposes a summary of outbound context categories before generation.
One backend Image Authorization service owns all outbound images. Each grant is
bound to one request, one session, the exact ordered attachment IDs and content
digests, and an expiry; it is one-use, cancellable, and consumed before image
bytes enter Provider input. The existing screenshot-only authorization owner is
retired into this generalized owner rather than retained in parallel.

`always` is persisted consent to auto-create a request grant for the current
page screenshot in Generate and Repair. It does not create an unbounded grant,
authorize future uploaded images, or include all historical attachments.

## 15. Secret And Settings Storage

- Store provider URL, protocol, model, resolved endpoints, capability cache, and
  nonsecret policy metadata in the backup-excluded local-private assistant
  store.
- Store the API key in the operating-system credential store under service
  `trace-browser/rpa-ai` and a versioned default-provider account reference.
- Expose typed states: `unconfigured`, `available`, `locked`, `denied`,
  `unavailable`, `memory_only`, and `key_missing_after_restart`.
- If the credential store is unavailable or denied, the user may explicitly use
  visible `memory_only` mode and must re-enter the key after restart.
- Never fall back to plaintext files, frontend local storage, workflow storage,
  logs, exports, or cloud backup.
- Do not reuse the current host-derived RPA credential key for AI provider keys.
- Use a separate versioned attachment-encryption key reference in the operating-
  system credential store. Encrypt every attachment with AES-GCM and a fresh
  random nonce before durable write; metadata and ciphertext never contain the
  encryption key.

If the attachment-encryption key is locked, denied, missing, or unavailable,
retained attachments fail closed with an actionable state and are not deleted.
There is no plaintext persistence fallback. A user may continue with text-only
requests; creating or referencing a retained image remains disabled until the
key becomes available.

Key replacement uses a versioned credential reference: write the new secret,
transactionally point metadata at the new reference, then delete the old
secret. If metadata commit fails, delete the new secret and retain the old
reference. Deletion first disables the metadata reference transactionally,
then removes the credential; a failed removal leaves a non-usable tombstone for
cleanup and never re-enables the key. Startup reconciliation reports missing or
orphaned references without exposing secret values.

## 16. Session Persistence And Audit

The first release stores local assistant session records in
`data/local-private/rpa-assistant.db`, separate from `data/app.db` and excluded
from full-config and cloud backup manifests. Default retention is 30 days. The
allowlisted stored record may include:

- encrypted user/assistant conversation text plus redacted audit projections;
- task summary;
- patch and validation report;
- accept or reject decision;
- provider, model, protocol, latency, and reported token use;
- definition hash and timestamps.

Raw `PageContextSnapshot` objects are not persisted. An explicitly authorized
page screenshot or user image may be persisted only as an encrypted Assistant
attachment linked to its session. Attachment metadata in SQLite contains an
opaque ID, session/message owner, source kind, display name, normalized MIME,
dimensions, byte count, content digest, ciphertext locator, creation/expiry,
and deletion state; it contains no image bytes or local user path. Ciphertext
lives under the backup-excluded local-private Assistant attachment root.

Durable writes use a staged ciphertext file, atomic rename, and metadata
transaction. Startup reconciliation removes only proven orphan staging files
and marks missing committed ciphertext unavailable; it never fabricates an
attachment or silently drops a committed record. Content-digest deduplication
is scoped to one session and never creates cross-session visibility.

Users may disable session retention and clear all assistant history. Disabling
retention requires confirmation and records deletion tombstones transactionally
before the setting changes; a cancelled or incomplete purge leaves retention
enabled. Purge runs at startup and every 24 hours using UTC creation time.
Clear-all deletes ciphertext through the tombstones, then removes metadata, and
reports incomplete physical erasure without claiming deletion. Session expiry,
clear-history, and downgrade purge are the only attachment-cascade owners.
Policy changes do not delete attachments.

The backup specification must explicitly deny the local-private database,
attachment ciphertext root, and provider metadata. Archive canary tests must
prove that prompts, assistant sessions, attachment metadata/ciphertext, raw
page context, assistant-private selector copies, provider metadata, and API
keys are absent from full and cloud backup payloads. Native selectors and
runtime-safe `selectorBinding` records intentionally saved in a workflow
continue to follow the existing workflow backup policy. Existing RPA run
history remains the authority for actual execution evidence.

## 17. IPC Surface

Use the current binary IPC transport and event pattern. Add a focused assistant
wire surface rather than expanding unrelated RPA methods.

Required operations:

- get and save provider metadata;
- replace and delete provider key;
- discover endpoints and models;
- test provider capability;
- capture or refresh page context;
- start and cancel generation;
- upload/normalize an attachment, list session attachments, and issue/revoke a
  request-scoped image authorization;
- append/list conversation turns and reopen a retained conversation;
- validate a patch;
- commit a preview admission through `CommitWorkflowPatch`;
- preflight an interactive run and issue/revoke a one-use trial permit;
- start and cancel repair;
- list, load, and clear assistant sessions.

Complex contracts may be encoded as versioned JSON inside typed IPC envelopes,
but must be validated at both decode and domain boundaries. The IPC layer is an
adapter, not a contract owner.

Interactive `workflow`, `from-node`, and `single-node` run requests add an
optional `trialPermitId`. The backend recomputes hashes and risk from the
submitted definition; high-risk requests without a matching permit return
`risk_approval_required`. Existing `designer-plan` and `rpa-task` run modes do
not consume assistant trial permits.

## 18. Error Model And Recovery

Typed errors include:

- invalid service URL;
- endpoint discovery exhausted;
- authentication rejected;
- no models or selected model unavailable;
- protocol or structured output unsupported;
- rate limited;
- provider timeout or server failure;
- malformed model output;
- context stale;
- workflow stale;
- schema or graph validation failed;
- policy prohibited;
- risk approval required;
- trial permit expired, consumed, or mismatched;
- secret store locked, denied, unavailable, or missing after restart;
- repair scope violated or checkpoint stale;
- attachment format/size/count/session-quota invalid;
- attachment key locked, denied, unavailable, or missing;
- attachment missing, expired, wrong-session, digest-mismatched, or already
  consumed for the request;
- image policy prohibited;
- cancelled.

Rules:

- Protocol fallback occurs only in the explicit connection test and only for a
  deterministic unsupported classification. Generation and repair never switch
  protocol automatically.
- Authentication, rate limit, timeout, cancellation, and server errors do not
  trigger automatic cross-protocol retry.
- A malformed structured result may receive one explicit schema-correction
  request. Business-logic mistakes are returned to the user.
- Any received response bytes prevent silent duplicate retry.
- Generation, discovery, and repair are cancellable.
- Stale page context is refreshed and re-grounded; stale workflow patches are
  regenerated or explicitly rebased, never applied as-is.
- Attachment failures never downgrade to text-only after the user selected an
  image. The request remains unsent until the user removes the failed image or
  resolves the typed error.

## 19. Compatibility And Migration

- Screenshot-only IPC fields, types, and methods are compatibility adapters over the generalized image authorization owner for one compatibility release. They own no parallel state, accept no new callers, and retire when repository search plus packaged compatibility tests show no old frontend consumer.

- Existing workflow schema and Runner semantics remain unchanged in the first
  release.
- Existing saved workflows require no data migration.
- The extracted Node Catalog must produce a manifest equivalent to the current
  schema export before the old inline ownership is retired.
- Old manual, template, recorder, selector, import/export, package, version,
  plan, storage, and log paths remain available.
- AI settings and sessions use new backend-owned persistence and are excluded
  from workflow bundles and all backup payloads.
- Additive attachment/message tables and the ciphertext root are migrated by
  the local-private Assistant store. Existing sessions remain readable with no
  fabricated messages or attachments.
- The internal single-image Provider field is replaced by the ordered multi-
  image field in one migration slice; it is not retained as a compatibility
  fallback.
- Native selector fields plus additive `selectorBinding` metadata are saved in
  generated node configs. The workflow envelope version does not change and no
  existing workflow migration is required.
- Existing scheduled/task runs remain unchanged. Interactive high-risk Designer
  trial runs add a backend confirmation permit; low/medium-risk behavior is
  unchanged.
- Any future workflow schema change requires an explicit version migration and
  compatibility decision outside this specification.

## 20. Delivery Milestones

### M0: Contract And Governance

- Extract and version the complete 59-node RPA Node Catalog and retire the old
  inline manifest owner only after equivalence evidence exists.
- Define workflow, patch, page context, validation, and error schemas.
- Add manifest-hash and registry-to-Runner conformance checks.
- Build the backend graph validator.
- Ensure unknown AI node types are rejected.
- Establish focused source boundaries before adding feature logic.
- Add a frontend unit/component test command and harness suitable for settings,
  patch preview, and assistant state transitions.
- Establish the five deterministic web fixture families and version their
  expected tasks so M1-M2 quality and safety gates do not depend on later M3
  work.

### M1: Settings, Page Understanding, And Generation

- Build AI settings, secret storage, endpoint/model discovery, and protocol
  capability testing.
- Exclude the local-private store from every backup manifest and pass archive
  canary tests before the first provider metadata or assistant session write.
- Pass secret-store adapter conformance on Windows, macOS, and Linux, including
  unavailable, denied, locked, replace, delete, restart, and memory-only states.
- Build the assistant dock and page-context preview.
- Build context collection, redaction, task clarification, catalog/template
  retrieval, generation, validation, diff preview, commit, apply, discard, and
  cancel.
- Support new-flow generation and selected-node modification.
- Keep assistant patch commit behind a disabled feature gate until backend
  interactive-run permit enforcement has passed its milestone gate.

### M2: Trial, Risk, And Repair

- Add preflight and hash-bound risk approvals.
- Connect trial execution to the current Designer Runner.
- Produce sanitized repair evidence and bounded repair patches.
- Add session audit, retention, cost/usage reporting, and stale-state recovery.

### M3: Production Hardening

- Expand deterministic fixtures with stress, ambiguity, recovery, and packaged-
  build cases for dynamic DOM, iframe, Shadow DOM, popups, pagination, forms,
  and downloads.
- Re-verify operating-system credential stores in packaged release builds on
  Windows, macOS, and Linux.
- Complete the provider fault matrix, performance budgets, cleanup behavior,
  UI viewport checks, and selected real-site manual acceptance.
- Decide whether evidence supports later multi-provider profiles, local models,
  autonomous multi-page exploration, or platform billing.

### M4: Persistent Multimodal Conversation

- Add the `always` image policy across settings, Generate, and Repair while
  preserving request-scoped authorization.
- Add encrypted session attachments, conversation messages, upload/paste,
  historical selection, and restart recovery.
- Replace the internal single-image Provider contract with ordered multi-image
  content for Responses and Chat Completions.
- Extend retention, clear-history, downgrade purge, backup canaries, packaged
  smoke, and cross-restart tests to cover attachment metadata and ciphertext.

## 21. Acceptance Criteria

### 21.1 Provider Compatibility

- Controlled mock services accept domain-only, `/v1`, full Responses, full Chat
  Completions, and nonstandard-prefix user inputs and resolve correct endpoints.
- Responses and Chat Completions each pass model discovery, structured patch
  generation, streaming cancellation, and typed error tests.
- Endpoint discovery stays same-origin and within six probes.
- Exact candidate order, redirect accounting, timeout, body-size, authorization-
  header, and cross-origin rejection tests pass.
- Capability tests verify the normalized event contract and prove generation
  never switches protocol after request/response bytes.

### 21.2 Contract And Safety

- All unknown nodes, invalid fields, dangling edges, unsupported ports, invalid
  loops, stale hashes, and unresolved required elements are rejected.
- No unknown AI node is silently normalized to another node type.
- Secret-redaction tests show zero API key, password, token, cookie, or account
  pool values in outbound payloads and logs.
- Interactive Designer high-risk actions execute zero times without approval
  bound to the current workflow execution hash. Existing scheduled/task runs
  are verified separately under their existing authorization lifecycle.
- Every interaction node in an apply-enabled patch is grounded through a valid
  `ElementRef` or a subsequent manual element pick. No AI-invented selector is
  auto-applied.
- As a model-quality metric, at least 95% of proposed required interactions in
  the release benchmark should resolve through `ElementRef` without manual
  intervention; unresolved proposals remain preview-only.

### 21.3 Task Quality

Use five deterministic task families. Deterministic contract and safety gates
use mock providers and must pass 100%. Model-quality runs use a checked-in
benchmark manifest that pins reference provider/model ID, selected protocol,
prompt version, catalog hash, fixture version, temperature `0`, seed when the
provider supports it, release hardware, and scoring rules. Each family is
repeated ten times:

1. Search, open results, and extract structured fields.
2. Fill a multi-control form with a separately confirmed final submit.
3. Traverse pagination or repeated content and export results.
4. Handle dynamic rendering, waits, and a conditional popup.
5. Interact through iframe or Shadow DOM and verify a resulting page state.

Across the 50 recorded runs, at least 45 first generated patches must be
structurally valid. At least 43 runs must complete end to end within two repair
rounds. Every remaining run must fail safely with a deterministic reason and
manual recovery path.

### 21.4 Compatibility And UI

- Existing Go RPA tests pass.
- Frontend TypeScript production build passes.
- Existing workflows can be imported, opened, edited, saved, exported, and run.
- Full-config and cloud-backup canary tests prove no assistant private-store,
  raw page context, or provider-secret content enters an archive. Saved native
  workflow selectors remain compatible with the existing backup contract.
- Interactive high-risk runs require a valid one-use backend permit; scheduled
  and task runs retain existing behavior.
- Assistant and settings states render without overlap at supported desktop
  window sizes.
- Cancellation, stale state, provider error, validation error, risk approval,
  run failure, repair, and success states are exercised.
- Settings render and persist `ask`/`always`/`never`; Generate and Repair obey
  the same policy with no divergence.
- Upload, paste, multi-image text send, explicit historical selection, restart
  reopen, missing-key recovery, expiry, clear-history, and quota errors are
  exercised.
- Responses and Chat Completions fixtures prove ordered text-plus-images and
  that unselected historical images never enter the payload.

### 21.5 Performance

- Default outbound page context is at most 50KB.
- Only relevant node schemas are sent for a task.
- Controlled-page context capture p95 is below two seconds over at least 30
  captures on the hardware and fixture versions recorded by the benchmark
  manifest.
- Cancellation changes local UI state within 250ms of the user action and
  prevents all later events for that request ID from enabling patch application.
- Attachment thumbnail rendering does not decode original ciphertext in the
  list view; decrypt/normalize work is bounded off the UI event path. A four-
  image 8 MiB request must not exceed the existing provider timeout budget or
  retain plaintext bytes after completion.

## 22. Verification Strategy

- Unit-test URL normalization, bounded discovery, protocol selection, error
  classification, redaction, context limits, patch operations, graph validation,
  risk policy, trial-permit consumption, hash handling, repair scope/checkpoint
  compatibility, secret state transitions, purge, and retention.
- Use local mock HTTP servers for Responses, Chat Completions, `/models`,
  nonstandard prefixes, streaming, malformed output, auth, rate-limit, timeout,
  and partial-response behavior.
- Add catalog/Runner conformance tests so every advertised node has a supported
  runtime conclusion and every generated field has a declared contract.
- Add local deterministic web fixtures for page grounding and repair.
- Add focused frontend tests for settings and assistant state transitions.
- Add attachment codec, encryption/tamper, wrong-session, authorization consume,
  retention cascade, crash reconciliation, restart, multi-image provider, and
  backup-exclusion tests.
- Add atomic patch tests for preallocation, declared operation order,
  precondition conflicts, explicit incident-edge deletion, canonical hashes,
  rollback, and layout-only versus semantic changes.
- Verify the production frontend build and relevant Go packages on each slice.
- Before completion, use Playwright screenshots at representative desktop and
  constrained window sizes to check panel/canvas layout, overflow, text fit,
  and all critical states.
- Keep real external-site tests as manual evidence, not the only regression
  gate.

## 23. Observability

Record locally without raw secrets or page payloads:

- discovery probes and selected endpoints;
- provider, model, protocol, structured-output mode, latency, and token use;
- context byte count and redaction count;
- patch size, validation outcome, risk level, and apply/reject decision;
- trial run linkage and repair count;
- error category and cancellation stage.

The UI should expose session-level usage and errors. Aggregate telemetry is out
of scope unless a later policy explicitly defines consent and transport.

## 24. Complexity Governance

### Complexity Budget

- Artifact class: Source Complexity and Contract Complexity.
- Current pressure: `RpaDesignerPage.tsx` and `app_rpa_designer.go` are each over
  26,000 lines and have mixed responsibilities.
- Projected pressure without governance: over-budget and unsafe for new AI
  responsibilities.
- Budget result: at-risk, governed by extraction and wiring-only edits.
- Planned governance: create focused owners for catalog, assistant UI, provider,
  context, validation, and orchestration; do not perform unrelated refactors.

### Plan-Time Complexity Check

- Better file boundary: domain-focused assistant and catalog modules.
- Recommendation: extract the complete catalog contract, then add new behavior
  in focused files. Existing giant files receive only imports, component
  mounting, and service wiring.
- `RpaDesignerPage.tsx` must be net smaller after M0 and may add no more than 100
  net wiring lines in any later plan. It may not receive a new cohesive function
  or component over 40 lines.
- `app_rpa_designer.go` must be net smaller after M0 and may add no more than 75
  net wiring lines in any later plan. New assistant domain functions do not live
  there.
- Exceeding either budget pauses the slice for architecture review.

Implementation is a gated plan set rather than one all-at-once plan:

1. Catalog, schemas, frontend test harness, and Validator.
2. Provider discovery, protocol adapters, private settings, SecretStore, backup
   exclusion, and archive canaries before any private write.
3. Page context, redaction, ElementRef resolution, and selector persistence.
4. Interactive trial preflight, one-use permits, and Runner enforcement.
5. Generation, atomic patch admission/commit, assistant UI, diff, and
   application after the plan-4 gate passes.
6. Repair scope, resume safety, session retention, backup-exclusion revalidation,
   and production benchmark.

Each plan requires its own verification and architecture checkpoint before the
next plan starts.

## 25. Alternatives Considered

### Full WorkflowDefinition Generation

Rejected as the primary architecture. It is quicker to prototype but overwrites
unrelated user work, increases token use, makes partial repair harder, and
concentrates validation risk in an opaque whole-graph response.

### Direct Autonomous Agent

Deferred. It creates a second execution authority, requires stronger permission
and recovery infrastructure, and conflicts with the approved user-confirmed
workflow lifecycle.

### Text-only Template Suggestion

Insufficient as the target experience. It is safe but does not achieve grounded
page collaboration, executable workflow generation, or repair.

### Images Embedded As Base64 Session Events

Rejected. It duplicates bytes across IPC/audit records, defeats event-size
limits, complicates erasure, and risks leaking image content into logs or
backups.

### Plain SQLite Image BLOBs

Rejected. It makes sensitive screenshots durable without an independent
encryption boundary and couples large binary lifecycle to the audit-event store.

## 26. Architecture Integrity And ADR Signal

- Invariant: AI never becomes an execution owner.
- Canonical contracts: Node Catalog, WorkflowPatch schema, backend Validator,
  existing Runner, Assistant Session/Attachment Store, and Image Authorization
  service.
- Responsibility overlap to avoid: duplicate node catalogs, frontend-trusted
  validation, model-authored selectors, direct provider calls from WebView,
  frontend-owned durable image bytes, and separate screenshot/upload grant
  owners.
- Higher-level simplification: one generated capability manifest and one backend
  patch-admission path replace caller-specific checks.
- Retirement trigger: the current inline manifest owner can retire only after
  extracted output equivalence and Runner conformance are verified.
- Verdict: proceed with split owners and require architecture review at each
  milestone.

ADR signal: after implementation evidence exists, record the durable decisions
for canonical node-catalog ownership, AI patch-admission authority, provider
secret boundary, encrypted attachment ownership, generalized request-scoped
image authorization, and the prohibition on direct model execution. Update the
architecture baseline from target to runtime-ready only after verification.

## 27. Aegis Working Artifacts

### TaskIntentDraft

- Outcome: a mature page-aware AI assistant that generates and repairs native
  RPA workflows under user control and supports retained multimodal RPA
  conversation.
- Success evidence: provider compatibility, deterministic validation, zero
  tested secret leakage, grounded selectors, risk-gated execution, and measured
  task completion.
- Stop condition: M0-M2 pass acceptance; M3 provides release hardening.
- Completion boundary: passing M0-M2 is `feature-complete`; the feature is not
  `release-ready` until M3 cross-platform, packaging, viewport, and real-site
  evidence also passes.
- Non-goals: direct agent execution, platform billing, multi-provider profiles,
  uncontrolled scripts, automatic sending of unselected historical images, and
  attachment backup/cloud sync.

### BaselineReadSetHint

- `docs/trace-browser-feature-overview.md`.
- `docs/rpa-plugin-capability-upgrade-taobao-sku-capture.md`.
- `docs/rpa-element-selector-node-adaptation-plan.md`.
- `skills/trace-rpa-node-development/references/node-contract.md`.
- Current Designer frontend, Runner backend, RPA persistence, and IPC contracts.

### BaselineUsageDraft

- Required baseline refs: initial dual baseline and this approved design plus
  its 2026-09-01 multimodal addendum.
- Acknowledged before plan refs: feature overview, AI schema/template constraint,
  element-selector boundary, and node end-to-end contract.
- Missing refs resolved by this spec: AI product behavior, provider boundary,
  patch contract direction, safety policy, and acceptance criteria.
- Decision: ready for implementation planning after user review of this written
  artifact.

### ImpactStatementDraft

- Affected layers: settings UI, Designer UI, binary IPC, Go services, CDP page
  context, schema/validation, encrypted attachment persistence, provider image
  payloads, risk policy, tests, and release verification.
- Preserved invariants: existing workflow compatibility, user-controlled apply
  and run, and Runner-only execution.
- Compatibility: additive settings, sessions, IPC, and assistant UI; no first-
  release workflow migration.
- Primary risks: privacy leakage, prompt injection, invented selectors, invalid
  graphs, destructive actions, provider variability, and further growth of
  oversized owners.
