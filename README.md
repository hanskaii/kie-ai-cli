# kie CLI

[![release](https://img.shields.io/github/v/release/hanskaii/kie-ai-cli?style=flat-square)](https://github.com/hanskaii/kie-ai-cli/releases)
[![license](https://img.shields.io/github/license/hanskaii/kie-ai-cli?style=flat-square)](./LICENSE)

Generate images, video and music from the terminal using 130+ [kie.ai](https://kie.ai)
models — Nano Banana, GPT Image 2, Seedream, Flux-2, Ideogram, Veo, Kling,
Seedance, Wan, ElevenLabs and more — through one API and one credit balance.

Single static binary, Go standard library only, no runtime dependencies.

```
▗▖ ▗▖▗▄▄▄▖▗▄▄▄▖    kie CLI
▐▌▗▞▘  █  ▐▌       All kie.ai image, video and music models in one place.
▐▛▚▖   █  ▐▛▀▀▘    51 image  77 video  6 music
▐▌ ▐▌▗▄█▄▖▐▙▄▄▖    hanskaii/kie-ai-cli
```

## Contents

- [Install](#install)
- [Quickstart](#quickstart)
- [Examples](#examples)
- [Models](#models)
- [Commands](#commands)
- [Flags](#flags)
- [Batches](#batches)
- [Updating](#updating)
- [Uninstall](#uninstall)
- [Troubleshooting](#troubleshooting)
- [Development](#development)
- [License](#license)

## Install

### macOS / Linux — curl

```bash
curl -fsSL https://raw.githubusercontent.com/hanskaii/kie-ai-cli/main/install.sh | sh
```

Install somewhere else, or pin a version:

```bash
curl -fsSL https://raw.githubusercontent.com/hanskaii/kie-ai-cli/main/install.sh | sh -s -- --prefix=$HOME/.local
curl -fsSL https://raw.githubusercontent.com/hanskaii/kie-ai-cli/main/install.sh | sh -s -- --tag v0.1.0
```

### From source (Go 1.21+)

```bash
git clone https://github.com/hanskaii/kie-ai-cli.git && cd kie-ai-cli && make build
```

### Manual

Download the archive for your OS and architecture from
[Releases](https://github.com/hanskaii/kie-ai-cli/releases), extract it, and put
`kie` on your `$PATH`.

## Quickstart

Store your API key from [kie.ai/api-key](https://kie.ai/api-key):

```bash
kie auth set <your-key>
```

Generate an image and download the result:

```bash
kie gen create "a quiet beach at sunrise" --wait --out ./out
```

kie.ai has no session to log into — the key is sent on every request. Resolution
order: `--api-key` → `KIE_API_KEY` → `.env` (cwd, then next to the binary) →
`~/.config/kie/config.json` (mode 0600).

## Examples

### Nano Banana — fast and cheap

```bash
kie gen create "flat icon set, solid fill, no gradients" \
  --model google/nano-banana \
  --aspect 1:1 \
  --wait --out ./out
```

### GPT Image 2 — best in-image text, up to 4K

```bash
kie gen create "infographic of the global energy mix, flat icons, muted palette" \
  --model gpt-image-2-text-to-image \
  --aspect 3:4 --input resolution=4K \
  --wait --out ./out
```

At 4K this takes ~90s per image. For anything larger than a couple of images,
submit without `--wait` and collect later with `kie job wait`.

### Seedream 4.0 — photorealistic, highest raw resolution

```bash
kie gen create "product shot of a ceramic mug on concrete, soft daylight" \
  --model bytedance/seedream-v4-text-to-image \
  --input image_resolution=4K --input max_images=2 \
  --wait --out ./out
```

### Video — Veo, Kling, Seedance, Wan

```bash
kie model list --kind video --search kling

kie gen create "slow dolly through a forest clearing at dawn" \
  --model kling/v2-1-master-text-to-video \
  --input duration=5 \
  --wait --out ./out
```

### Image to video

Editing and image-to-* models take URLs, not files. Check what a model needs
first, then pass it with `--input`:

```bash
kie model show bytedance/v1-pro-image-to-video

kie gen create "camera pushes in slowly, cinematic" \
  --model bytedance/v1-pro-image-to-video \
  --input image_url=https://example.com/frame.png \
  --wait --out ./out
```

### Music and speech

```bash
kie model show elevenlabs/text-to-speech-multilingual-v2   # lists the voice ids

kie gen create "A calm weather report for a rainy Tuesday." \
  --model elevenlabs/text-to-speech-multilingual-v2 \
  --input voice=EkK5I93UQWFDigLMpZcX \
  --wait --out ./out
```

The prompt lands in whichever field the model calls it — `text` here, `prompt`
elsewhere. Required parameters that have no flag (`voice`) are checked before
anything is submitted.

### Submit now, collect later

```bash
kie gen create "a red fox in snow" --model gpt-image-2-text-to-image
# → task_abc123

kie job wait task_abc123 --download --out ./out
```

### Scripting

Output is text on a terminal and JSON when piped, so nothing needs `--json` to
be script-safe:

```bash
kie gen create "a red fox" | jq -r '.data.results[0].taskId'
kie model list --kind image --ids | grep seedream
```

## Models

130+ image, video and music models. The full table is in [MODELS.md](./MODELS.md);
the live list is `kie model list`.

```bash
kie model list                       # everything
kie model list --kind video          # by modality
kie model list --search seedream     # by name, id, vendor
kie model show gpt-image-2-text-to-image
```

The catalog is generated from the kie.ai docs and embedded in the binary, so
`kie model show` reports the exact parameters, enums and defaults each model
accepts — and `kie gen` refuses a missing required parameter *before* spending
credits.

Any parameter the CLI does not model explicitly goes through `--input`:

```bash
kie gen create "..." -m qwen/text-to-image --input guidance_scale=3 --input acceleration=high
```

Values are coerced: `true`/`false` → boolean, numeric → number, everything else
stays a string.

Chat/LLM models are intentionally out of scope: they are a chat completion API,
not a generation task.

## Commands

| Command | Purpose |
|---|---|
| `kie auth` | set / show / clear the API key |
| `kie model` | list models, inspect parameter schema |
| `kie gen` | create generations, run batches |
| `kie job` | status, wait, download results |
| `kie account` | credit balance |
| `kie version` | print build info |

Run `kie help <command>` for details, e.g. `kie help gen`.

The shorter spellings work too: `kie generate`, `kie models`, `kie batch`,
`kie status`, `kie watch`, `kie download`, `kie credits`.

## Flags

| Flag | Purpose |
|---|---|
| `--model, -m` | model id (default `google/nano-banana`) |
| `--aspect, -a` | aspect ratio, mapped to whatever the model calls it |
| `--format, -f` | output format |
| `--seed` | seed |
| `--negative` | negative prompt |
| `--count, -n` | how many tasks to submit |
| `--out, -o` | download directory |
| `--wait, -w` | poll until finished, then download |
| `--input k=v` | any other model parameter, repeatable |
| `--json` | force JSON output (the default when piped) |
| `--no-color` | disable colour |
| `--api-key` | override the stored key |

## Batches

`kie gen batch` reads one prompt per line and is built for runs that outlive a
terminal session:

```bash
kie gen batch prompts.txt -m gpt-image-2-text-to-image -o ./raw --dry-run
kie gen batch prompts.txt -m gpt-image-2-text-to-image -o ./raw --wait \
  --concurrency 4 --wait-interval 5s --wait-timeout 20m
```

- **Every task id is journalled the moment it is issued** —
  `<out>/.kie-journal.json`, written atomically. A run killed halfway has
  already been charged; the journal is what stops the next run paying twice.
- **Entries are keyed by `sha1(model+prompt)`**, not line number, so reordering
  the prompt file does not orphan paid work.
- **Failures are isolated** — a bad submit is recorded against its own entry and
  the batch continues.
- **A timeout leaves the entry `submitted`, never `fail`** — we stopped
  watching; the job did not die.

Rerunning the same file resumes: finished prompts are skipped, submitted ones
are polled (never resubmitted), failed ones need `--retry-failed`.

Rate limit: 20 new tasks per 10 seconds per account, not queued. Submission is
serial with a `--delay-ms 700` gap; polling is parallel.

## Updating

```bash
curl -fsSL https://raw.githubusercontent.com/hanskaii/kie-ai-cli/main/install.sh | sh
```

Pin a release:

```bash
curl -fsSL https://raw.githubusercontent.com/hanskaii/kie-ai-cli/main/install.sh | sh -s -- --tag v0.1.0
```

## Uninstall

```bash
sudo rm /usr/local/bin/kie /usr/local/bin/kie.install.json
rm -rf ~/.config/kie
```

## Troubleshooting

**`no kie.ai API key found`** — run `kie auth set <key>`, or check
`kie auth show` to see which source is winning.

**`unknown model "x"`** — the CLI suggests near matches; `kie model list --search x`
finds the rest. The marketing name is not always the API id
(`gpt-image-2` → `gpt-image-2-text-to-image`).

**`<model> needs image_url (string)`** — that model takes URLs rather than text.
`kie model show <id>` lists exactly what it requires.

**HTTP 429** — more than 20 submissions in 10 seconds. Batches already pace
themselves; raise `--delay-ms` if you are driving the CLI from your own loop.

**A batch was interrupted** — just rerun the same command. Check first with
`--dry-run`; `resume` counts tasks already paid for.

## Development

```bash
make build      # build ./kie
make check      # gofmt, go vet, install.sh syntax
make catalog    # regenerate the model catalog from docs.kie.ai
```

Layout:

```
cmd/kie             entry point
internal/cli        command surface: parsing, dispatch, rendering
internal/catalog    generated model catalog + input building
internal/kie        API client, task polling, downloads
internal/jobs       resumable batch runner and its journal
internal/config     API key resolution and storage
tools/gen_catalog.py  regenerates internal/catalog/catalog.json + MODELS.md
```

Adding a model is a regenerate (`make catalog`), not a code change.

## License

[MIT](./LICENSE)
