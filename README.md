# kie

A dependency-free CLI for the [kie.ai](https://kie.ai) unified generative API —
image, video, music and LLM models through one endpoint, one credit system.

Stdlib-only Go. Single static binary. Every command prints one JSON envelope, so
it chains safely in scripts.

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/hanskaii/kie-ai-cli/main/install.sh | sh
```

Options:

```bash
curl -fsSL https://raw.githubusercontent.com/hanskaii/kie-ai-cli/main/install.sh | sh -s -- --prefix=$HOME/.local
curl -fsSL https://raw.githubusercontent.com/hanskaii/kie-ai-cli/main/install.sh | sh -s -- --tag v0.1.0
curl -fsSL https://raw.githubusercontent.com/hanskaii/kie-ai-cli/main/install.sh | sh -s -- --from-source
```

Or build it yourself (Go 1.21+):

```bash
git clone https://github.com/hanskaii/kie-ai-cli.git && cd kie-ai-cli && make build
```

## Quick start

```bash
kie login                                   # paste your key from https://kie.ai/api-key
kie credits
kie generate "a red fox in snow, flat vector" --wait --out ./out
```

The key resolves in this order: `--api-key` → `KIE_API_KEY` → `.env` in the
current directory → `.env` next to the binary → `~/.config/kie/config.json`
(written by `kie login`, mode 0600).

## Commands

| Command | What it does |
| --- | --- |
| `kie login` / `logout` / `config` | Save, remove, and inspect the API key |
| `kie models` | Registered model ids and their labels |
| `kie credits` | kie.ai balance |
| `kie generate "<prompt>"` | Submit one or more tasks (`--count`), optionally `--wait` |
| `kie status <taskId>` | Raw task record |
| `kie watch <taskId...>` | Poll until done, `--download` the results |
| `kie download <taskId>` | Fetch the files of a finished task |
| `kie batch <prompts.txt>` | Resumable, parallel, journalled batch run |
| `kie version` / `help` | — |

Common flags: `--model/-m`, `--aspect/-a`, `--format/-f`, `--seed`, `--negative`,
`--count/-n`, `--out/-o`, `--wait/-w`, `--input key=value`.

### `--input` is the escape hatch

Vendors disagree on parameter names, and the CLI only models the common ones.
Anything else goes straight through:

```bash
kie generate "product shot" -m bytedance/seedream-v4-text-to-image \
  --input image_resolution=4K --input max_images=2 --wait -o ./out
```

Values are coerced: `true`/`false` → bool, numeric → number, everything else
stays a string. Use this before editing code.

## Batches that survive being killed

Generation is asynchronous and slow (GPT Image 2 at 4K takes ~90 s), so any batch
worth running outlives a comfortable terminal session. `kie batch` is built
around that:

- **Every task id is flushed to a journal the moment it is issued** —
  `<out>/.kie-journal.json`, atomically replaced. A run killed halfway has
  already been charged; the journal is what stops the next run paying twice.
- **Entries are keyed by `sha1(model+prompt)`**, not line number, so reordering
  the prompt file does not orphan paid work.
- **Failures are isolated.** A bad submit is recorded against its own entry and
  the batch continues.
- **A timeout leaves the entry `submitted`, never `fail`** — we stopped
  watching; the job did not die.

Check the plan before spending:

```bash
kie batch prompts.txt -m gpt-image-2-text-to-image -o ./raw --dry-run
kie batch prompts.txt -m gpt-image-2-text-to-image -o ./raw --wait \
  --concurrency 4 --wait-interval 5s --wait-timeout 20m
```

Rerunning the same file resumes: done prompts are skipped, submitted-but-unfinished
ones are polled (never resubmitted), failed ones need `--retry-failed`.

## Models

`kie models` lists what is registered. Adding one is a single entry in
[models.go](models.go) — the API uses the same `createTask` endpoint for image,
video, music and text, so nothing else changes.

Confirm the exact id on <https://kie.ai/market> first: the marketing slug is not
always the API id (`gpt-image-2` → `gpt-image-2-text-to-image`).

## Rate limits and cost

20 new tasks per 10 s per account; excess returns HTTP 429 and is **not** queued.
Submission is deliberately serial with a `--delay-ms 700` gap. Polling runs in
parallel (`--concurrency`).

Credits are roughly $0.005 each. Video and music cost substantially more than
image — check `--dry-run` before batching.

## Environment

| Variable | Purpose |
| --- | --- |
| `KIE_API_KEY` | API key |
| `KIE_BASE_URL` | API root override (default `https://api.kie.ai`) |
| `KIE_CONFIG` | Config file path override |
| `XDG_CONFIG_HOME` | Config directory base |

## License

MIT
