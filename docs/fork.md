# This fork's own changes

magpie is upstreamed at [yetone/magpie](https://github.com/yetone/magpie).
This fork ([halfking/magpie](https://github.com/halfking/magpie), mirrored at
`kaixuan/official-deploy/magicpie`) carries upstream's main and adds the
changes below. Everything else is upstream's: `git log upstream/main..main`
names this fork's commits, `git diff upstream/main..main` its changes, and
`docs/` is upstream's documentation, kept in step with upstream's code.

## What a user sees

### The provider comes before the model in a name

The agents' model lists, and `magpie models` with them, name each model
with its provider before it ("DeepSeek · DeepSeek V4") instead of after it
("DeepSeek V4 · DeepSeek"). The provider's name is what tells two
providers' same-named models apart, and a picker that cuts a long name at
its end used to keep the model's own name instead, leaving the model
nameless; the provider first also keeps each provider's models together
when a picker sorts by name.

A user who chose the other way keeps it (`settings.ProviderLast`), and a
settings file written before the choice existed is read as it was
(`settings.settleNames`, `settings.NamesSettled`). Upstream has the option
too (`provider.SuffixFirst`), so what differs is which way it goes by
default.

Which way it is, is the server's to say (`provider.SuffixMode`), and the
page reads it (`suffixMode`, with `suffixModeBase` for the mode under the
page's two over it) instead of working the rule out a second way: the
page's own copy missed what a file that never chose says, and it put the
page over the budget the core's scripts are held to.

The server says it in both reads the page makes of the settings: the
settings read (`settingsState`) and the state (`stateJSON.Settings`). The
page reads the mode out of the settings the state carries, and a state
read replaces the page's copy of the settings, so a mode only the
settings read carries is lost as soon as the state comes in: the page
fell back to the provider before the name, whatever the user chose.

### The upstream gateways' models are filtered out of this one's list

When this magpie is registered as a provider to an upstream gateway (say
`llm.itestu.cn`), the models it serves back would otherwise include the ones
that gateway itself gave it, so the two would see each other in a circle.
The setting `upstreamFilterDomains` names the upstream gateways to keep out
of this one's own model list:

```json
{"upstreamFilterDomains": ["llm.itestu.cn", "llm.kxpms.cn", "192.168.31.211"]}
```

A name is matched as a substring of the provider's address, so
`192.168.31.211` covers `192.168.31.211:3425` too. Only Remote magpie
providers are looked at, and nothing is filtered until a name is set. The
list is this computer's own: a sync or a restored backup never brings it
from another.

The models it hides are the ones in `/v1/models` when this magpie serves as
a provider, so the filtering happens where the list is written.

### The proxied drift says respect_system_proxy

When Codex talks to magpie through a proxy that cannot reach this
machine's loopback, the drift says `respect_system_proxy = true` under
`[features]` in Codex's config.toml, so Codex matches the system's bypass
list itself — macOS' list is otherwise unread by it, and the proxy
answers every turn with a 502. Upstream's proxied drift has no such line.

## Tooling

- [`scripts/gateway-register/`](../scripts/gateway-register/) — register this
  magpie as an LLM Gateway provider: the register, the model bindings, the
  quota sync and the usage read, in one portable script. Its
  [`TEST-REPORT.md`](../scripts/gateway-register/TEST-REPORT.md) holds what
  each round found.
- [`scripts/provision/`](../scripts/provision/) — put this fork's own vendor
  set on a machine: llm.itestu.cn first, then Vapeur, MiniMax, Zhipu's
  coding plan and the apiclaude relay on both its Anthropic and its OpenAI
  face. The script writes the providers, asks each vendor for its model
  list and sets the protocol each model is asked on; the other rebuilds the
  app and puts it in `/Applications`. The
  [`README.md`](../scripts/provision/README.md) has the runbook.
- [`tests/maestro/`](../tests/maestro/) — the Maestro flows that drive both
  ends of it (the gateway and this magpie), and how to run them locally.

## What is upstream's to fix

### The one red in this fork's CI — fixed upstream (2026-12-13)

`TestReadingKeepsARefusalsRest` (`internal/gateway/rest_resets_read_test.go`)
was red in this fork's CI, in the job `test (macos-latest, gateway)`:

```
--- FAIL: TestReadingKeepsARefusalsRest (10.05s)
    rest_resets_read_test.go:124: the reading that found the window less than full told no renewal
```

It was not this fork's. Upstream's own run 48980168116 (head 3e5d6c017,
2026-12-12) failed the same test in the same job with the same message, and
upstream tracks it in [yetone/magpie#9470](https://github.com/yetone/magpie/issues/9470).
The fork's `rest_resets_read_test.go` was byte-identical to upstream's, and the
fork's only non-test change in `internal/gateway` was `codex_desktop.go`'s
catalog marshal, nowhere near the reading path.

The fork left the test as upstream had it. Fixing it here would have changed
upstream's test inside the fork and hidden upstream's timing problem. So the
fork reported it instead — a comment on that issue with the CI evidence
(2026-12-13) — and upstream fixed it at the source:

- `c28187541` — "gateway tests: waitUsed waits for its own reading, not a value
  left over (#9470)": the test's `waitUsed` could be answered by an allowance an
  earlier test left read for `me@example.com`, so it went on with a telling
  that was not its own, and that telling was then weighed against the earlier
  test's. It now waits for a reading of its own (`provider.ReadUsageNow`), and
  the value it waits for is an `atomic.Int64` the reading's goroutine reads.
- `468cb043a` — the wait helper beside it, in the shared lessons.

Upstream's own runs are green at `10bcccb5c`. The fork's sync of upstream
(merge `3ab3b5caa`, upstream `10bcccb5c`) brought that fix in, so the red went
away at the source rather than by a change here. The fork's CI is no longer red
on that test.

### The red the sync brought in: TestWriterStreamAllocates under -race (2026-12-14)

The sync above also brought a red of upstream's own making, in the job
`test (ubuntu-latest, race)`:

```
--- FAIL: TestWriterStreamAllocates (0.56s)
    writer_alloc_test.go:70: a 1048724-byte stream: 143898168 bytes, 186562 allocations
    writer_alloc_test.go:72: a 1048724-byte stream allocated 143898168 bytes (137.21×)
```

The test is upstream's, added in `36f6f507a` ("redact: putting values back in a
stream copies no event it doesn't hold"); the fork's copy of
`internal/redact/writer_alloc_test.go` is byte-identical to upstream's. Measured
on upstream's own tree (`10bcccb5c`, Go 1.26.8 as `go.mod` pins it):

- with `-race`: 136.56×, 140.88×, 140.56× over three runs — the same red, and
  it does not go away when the test runs alone
- without `-race`: 8,894,952 bytes for the same 1,048,724-byte stream (8.5×),
  under the test's 10× bound, passing

So the code allocates under the bound; the race build is what crosses it.
Upstream's own CI is red on it too (run `49123820482`, head `36f6f507a`), and
upstream's own issue
[yetone/magpie#10100](https://github.com/yetone/magpie/issues/10100) is open on
it; the fork added its CI evidence and the measurements above as a comment there
rather than opening a second issue.

The fork does not patch it: that would change upstream's test inside the fork.
`b9b74b255` ("TestMarshalRawAllocatesOnce skips under -race like its sibling")
is upstream's own shape for a test like this. Until upstream fixes it, the
fork's CI carries that one red in the race job.

### Four dead references in upstream's docs

Upstream's `docs/` names four things that are not in the tree. The fork
carries the corrections, and reports them in
[yetone/magpie#10020](https://github.com/yetone/magpie/issues/10020):

- `internal/gui/assets/routing.js` (`docs/subsystems/gateway-routing.md:692`)
  — the Routing page's client is `internal/gui/assets/plugins/routing/client.js`.
- `internal/gateway/kiro.go` and its `buildKiro`
  (`docs/subsystems/gateway-routing.md:1001`) — Kiro's built-in was retired in
  615732af6 (2026-10-17) and the file went with it; the paragraph is rewritten
  to say the built-in is gone.
- `webdav_cli.go` at the repository root
  (`docs/subsystems/sync-backup.md:121`) — it is at `internal/cli/webdav_cli.go`.
- `plugin.CarriedAuth` (`docs/subsystems/sync-backup.md:767`) — the function
  is `plugin.AuthEntries`, renamed in 900ae0fa5.

## What upstream took back

### The fourth Codex sign-in mode (2026-12-09)

60b3ac53d added a fourth Codex sign-in mode, "magpie API, account kept",
and the bare model names Codex keeps of its own. Upstream has since done
the same thing its own way (`codexcat.WithBareSlugs`,
`gateway.codexOwnOffMagpie`), so the files that commit touched are
upstream's own now and the mode it described is upstream's "magpie API"
mode. The commit stays in this fork's history; its subject line no longer
describes the tree.

## What this fork removed

### The balance module (2026-12-09)

`internal/provider/balance/` and `internal/provider/balance_adapter.go`
were a plugin-shaped rewrite of the balance read, added in e8484a044 as
the first of four planned phases. It was removed on 2026-12-09, before the
upstream sync it had never been reviewed against, because:

- **nothing called it.** The adapter's six exported functions had no
  caller in the tree, and the balances magpie shows come from upstream's
  `internal/provider/balance.go` all the same.
- **it duplicated what upstream already had.** The same endpoint
  (`https://api.deepseek.com/user/balance`) with a second parser for it,
  which had already drifted from upstream's: the currencies were not
  ordered as upstream orders them (upstream's order changes between reads,
  and the one an alert follows must not swap), and EUR and GBP carried a
  sign upstream does not give them.
- **it was broken where it would have been used.** A provider with its own
  Balance URL reached a nil interface and panicked (the generic provider
  was never registered), the batch read dropped each provider's own error,
  and the only test that made a real request was skipped whole.

The commit that added it is kept, so the module can be brought back:

```sh
git checkout e8484a044 -- internal/provider/balance internal/provider/balance_adapter.go
```

Bring it back only with a caller, and against upstream's own balance read
rather than beside it.
