package cli

// help.go — the front door.

import (
	"fmt"
	"os"
	"strings"

	"github.com/hanskaii/kie-ai-cli/internal/catalog"
)

const logo = `▗▖ ▗▖▗▄▄▄▖▗▄▄▄▖
▐▌▗▞▘  █  ▐▌   
▐▛▚▖   █  ▐▛▀▀▘
▐▌ ▐▌▗▄█▄▖▐▙▄▄▖`

// banner pads by rune count, not bytes: the logo is block-drawing characters.
func banner() string {
	counts := catalog.CountByKind()
	right := []string{
		paint(bold, paint(yellow, "kie CLI")),
		paint(dim, "All kie.ai image, video and music models in one place."),
		paint(dim, fmt.Sprintf("%d image  %d video  %d music",
			counts["image"], counts["video"], counts["music"])),
		paint(dim, "hanskaii/kie-ai-cli"),
	}

	var b strings.Builder
	for i, line := range strings.Split(logo, "\n") {
		b.WriteString(paint(yellow, line))
		b.WriteString(strings.Repeat(" ", 4))
		if i < len(right) {
			b.WriteString(right[i])
		}
		b.WriteString("\n")
	}
	return b.String()
}

func printRootHelp() {
	fmt.Print(banner())
	fmt.Print(`
` + paint(bold, "Usage:") + `
  kie <command> [flags]

` + paint(bold, "Commands:") + `
  auth      Set, show, clear the API key
  model     List models, inspect parameters
  gen       Create generations, run batches
  job       Status, wait, download results
  account   Credits balance
  version   Print build info

` + paint(bold, "Examples:") + `
  kie auth set <api-key>
  kie model list --kind video
  kie gen create "a red fox in snow" --model google/nano-banana --wait
  kie gen batch prompts.txt --model gpt-image-2-text-to-image --out ./raw --wait
  kie job wait <taskId> --download --out ./out

` + paint(bold, "Flags:") + `
  --json         raw JSON output (default when piped)
  --no-color     disable colour
  --api-key      override the stored key
  -h, --help     command help

Run "kie help <command>" for details, e.g. "kie help gen".
`)
}

var helpTopics = map[string]string{
	"auth": `kie auth - the kie.ai API key

kie.ai authenticates with an API key on every request; there is no session to
log into.

  kie auth set <key>       save & verify the key (use "-" to read stdin)
  kie auth show            show which key is in effect and where it came from
  kie auth clear           delete the stored key

Resolution order, most explicit first:
  --api-key > KIE_API_KEY > .env (cwd, then next to the binary)
            > ~/.config/kie/config.json

Examples:
  kie auth set sk-...
  kie auth set - < key.txt
  kie auth show`,

	"model": `kie model - the model catalog

  kie model list [--kind image|video|music] [--search text] [--vendor name] [--ids]
  kie model show <modelId> [--seconds 5] [--count 1]

The catalog is generated from the kie.ai docs and embedded in the binary, so
"model show" reports the exact parameters, enums and defaults a model accepts.

The CREDIT column is the published rate card: a range when the model has
several tiers, "n/s" when it is billed per second of output, and "?" when
kie.ai does not publish a price for it. 1 credit is about $0.005. "model show"
lists every tier with the money worked out - pass --seconds and --count to
price the run you actually plan to make.

Examples:
  kie model list --kind music
  kie model list --search seedream
  kie model show bytedance/seedance-2-5 --seconds 8
  kie model show bytedance/seedream-v4-text-to-image`,

	"gen": `kie gen - create generations

  kie gen create "<prompt>" [flags]
  kie gen batch <prompts.txt> [flags]

Flags:
  --model, -m     model id (default google/nano-banana)
  --aspect, -a    aspect ratio, mapped to whatever the model calls it
  --format, -f    output format
  --seed          seed
  --negative      negative prompt
  --count, -n     how many tasks to submit (create only)
  --out, -o       download directory (default .)
  --wait, -w      poll until finished, then download
  --input k=v     any other model parameter, repeatable

Batch flags:
  --concurrency   parallel pollers (default 4)
  --wait-interval poll interval (default 3s)
  --wait-timeout  give up watching after (default 15m)
  --journal       journal path (default <out>/.kie-journal.json)
  --dry-run       print the plan and the credit estimate, submit nothing
  --retry-failed  resubmit prompts recorded as failed
  --delay-ms      gap between submissions (default 700, the rate limit)

Slow models are best submitted without --wait, then collected with "kie job
wait". Rate limit: 20 new tasks per 10 seconds, not queued.

Examples:
  kie gen create "a red fox in snow" --wait --out ./out
  kie gen create "product shot" -m bytedance/seedream-v4-text-to-image --input image_resolution=4K
  kie gen batch prompts.txt -m gpt-image-2-text-to-image -o ./raw --dry-run`,

	"job": `kie job - track and fetch tasks

  kie job status <taskId>
  kie job wait <taskId...> [--interval 3s] [--timeout 10m] [--download] [--out dir]
  kie job download <taskId> [--out dir]

Examples:
  kie job status task_abc
  kie job wait task_abc task_def --download --out ./out`,

	"account": `kie account - billing

  kie account credits     kie.ai credit balance

Credits are roughly $0.005 each. Video and music cost substantially more than
image, so check "kie gen batch --dry-run" before a large run.`,

	"version": `kie version - print the build version`,
}

func printHelp(args []string) {
	if len(args) == 0 {
		printRootHelp()
		return
	}
	topic := canonical(args[0])
	text, ok := helpTopics[topic]
	if !ok {
		fmt.Fprintf(os.Stderr, "no help topic for %q\n", args[0])
		printRootHelp()
		return
	}
	fmt.Println(text)
}
