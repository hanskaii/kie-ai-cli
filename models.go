package main

import "fmt"

// ModelSpec describes how to build the `input` payload for a given kie.ai
// model. Only models verified against the live API are listed. Extend after
// confirming the exact model id on https://kie.ai/market — the marketing slug
// is NOT always the API id (gpt-image-2 -> gpt-image-2-text-to-image).
type ModelSpec struct {
	Label         string
	AspectParam   string
	AspectDefault string
	FormatParam   string
	FormatDefault string
	Defaults      map[string]interface{}
}

var Models = map[string]ModelSpec{
	"gpt-image-2-text-to-image": {
		Label:         "GPT Image 2 (OpenAI) - best in-image text, up to 4K",
		AspectParam:   "aspect_ratio",
		AspectDefault: "1:1",
		Defaults:      map[string]interface{}{"resolution": "4K"},
	},
	"google/nano-banana": {
		Label:         "Nano Banana - fast & cheap general-purpose text-to-image",
		AspectParam:   "aspect_ratio",
		AspectDefault: "1:1",
		FormatParam:   "output_format",
		FormatDefault: "png",
		Defaults:      map[string]interface{}{},
	},
	"bytedance/seedream-v4-text-to-image": {
		Label:         "Seedream 4.0 - photorealistic, highest raw resolution",
		AspectParam:   "image_size",
		AspectDefault: "square_hd",
		Defaults:      map[string]interface{}{"image_resolution": "1K", "max_images": 1, "nsfw_checker": true},
	},
	"flux-2/flex-text-to-image": {
		Label:         "Flux-2 - photorealistic text-to-image",
		AspectParam:   "aspect_ratio",
		AspectDefault: "1:1",
		Defaults:      map[string]interface{}{"resolution": "1K", "nsfw_checker": false},
	},
	"qwen/text-to-image": {
		Label:         "Qwen - photorealistic text-to-image",
		AspectParam:   "image_size",
		AspectDefault: "square_hd",
		FormatParam:   "output_format",
		FormatDefault: "png",
		Defaults: map[string]interface{}{
			"num_inference_steps":   30,
			"guidance_scale":        2.5,
			"enable_safety_checker": true,
			"negative_prompt":       "",
			"acceleration":          "none",
		},
	},
	"qwen2/text-to-image": {
		Label:         "Qwen2 - fast text-to-image",
		AspectParam:   "image_size",
		AspectDefault: "16:9",
		FormatParam:   "output_format",
		FormatDefault: "png",
		Defaults:      map[string]interface{}{"seed": 0},
	},
	"ideogram/v3-text-to-image": {
		Label:         "Ideogram V3 - typography, logos",
		AspectParam:   "image_size",
		AspectDefault: "square_hd",
		Defaults:      map[string]interface{}{"rendering_speed": "BALANCED", "style": "AUTO", "expand_prompt": true},
	},
}

const DefaultModel = "google/nano-banana"

type BuildOpts struct {
	Prompt   string
	Aspect   string
	Format   string
	Seed     *int
	Negative *string
	Extra    map[string]interface{}
}

func BuildInput(modelId string, opts BuildOpts) (map[string]interface{}, error) {
	spec, ok := Models[modelId]
	if !ok {
		return nil, fmt.Errorf("unknown model %q. Run \"kie models\" to see supported models", modelId)
	}

	input := map[string]interface{}{"prompt": opts.Prompt}
	for k, v := range spec.Defaults {
		input[k] = v
	}

	aspect := opts.Aspect
	if aspect == "" {
		aspect = spec.AspectDefault
	}
	input[spec.AspectParam] = aspect

	if spec.FormatParam != "" {
		format := opts.Format
		if format == "" {
			format = spec.FormatDefault
		}
		input[spec.FormatParam] = format
	}

	if opts.Seed != nil {
		input["seed"] = *opts.Seed
	}
	if opts.Negative != nil {
		if _, exists := input["negative_prompt"]; exists {
			input["negative_prompt"] = *opts.Negative
		}
	}
	for k, v := range opts.Extra {
		input[k] = v
	}
	return input, nil
}
