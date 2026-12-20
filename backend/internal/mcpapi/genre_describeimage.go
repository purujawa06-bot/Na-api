package mcpapi

import (
	"context"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func init() {
	RegisterGenre("describeimage", addDescribeImageTools)
}

func addDescribeImageTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "describeimage_ask_with_image",
		Description: "Ask a question about an image using DescribeImage.ai chat-with-image (Gemini vision). Provide an image via image_url or image_base64 plus a prompt; optionally pass previous messages for follow-up questions. Returns the AI answer as text. No login or captcha is required for the free tier.",
	}, describeImageAskWithImage)
}

type describeImageMessageInput struct {
	Role    string `json:"role,omitempty" jsonschema:"Message role: user or assistant (ai/model also accepted). Ignored when type is set with a non-empty value."`
	Type    string `json:"type,omitempty" jsonschema:"Upstream message type: user or ai. Takes precedence when role is empty."`
	Content string `json:"content" jsonschema:"Message text content."`
}

type describeImageAskInput struct {
	Prompt           string                      `json:"prompt" jsonschema:"The question or instruction to ask about the image, for example 'Describe this image in detail' or 'What text is visible in this image?'"`
	ImageURL         string                      `json:"image_url,omitempty" jsonschema:"Public http(s) URL of the image to ask about. Either image_url or image_base64 is required. The server downloads the image (max 20 MiB) and forwards it to DescribeImage.ai."`
	ImageBase64      string                      `json:"image_base64,omitempty" jsonschema:"The image as a base64 data URL (data:image/jpeg;base64,...) or raw base64 string. JPEG, PNG, GIF, WebP, BMP, AVIF, and HEIC are supported, max 20 MiB. Either image_url or image_base64 is required."`
	ImageContentType string                      `json:"image_content_type,omitempty" jsonschema:"MIME type of a raw base64 image without a data URL prefix, for example image/jpeg. Detected automatically from the image bytes when possible."`
	Language         string                      `json:"language,omitempty" jsonschema:"Answer language code, for example en, id, es, de, ja. Default: en."`
	Messages         []describeImageMessageInput `json:"messages,omitempty" jsonschema:"Previous conversation history for follow-up questions, oldest first. Each entry has a role (user or assistant) and content."`
}

type describeImageAskOutput struct {
	Answer    string              `json:"answer"`
	Prompt    string              `json:"prompt"`
	Language  string              `json:"language"`
	ImageKind string              `json:"image_kind"`
	Model     string              `json:"model,omitempty"`
	Usage     *describeImageUsage `json:"usage,omitempty"`
}

func describeImageAskWithImage(ctx context.Context, _ *mcp.CallToolRequest, in describeImageAskInput) (*mcp.CallToolResult, describeImageAskOutput, error) {
	prompt := strings.TrimSpace(in.Prompt)
	if prompt == "" {
		return nil, describeImageAskOutput{}, errors.New("prompt is required")
	}
	if strings.TrimSpace(in.ImageURL) == "" && strings.TrimSpace(in.ImageBase64) == "" {
		return nil, describeImageAskOutput{}, errors.New("image_url or image_base64 is required")
	}

	language := strings.ToLower(strings.TrimSpace(in.Language))
	if language == "" {
		language = describeImageDefaultLang
	}

	image, isURL, isBlobURL, kind, err := prepareDescribeImage(ctx, in.ImageURL, in.ImageBase64, in.ImageContentType)
	if err != nil {
		return nil, describeImageAskOutput{}, err
	}

	messages := normalizeDescribeMessages(in.Messages)
	answer, model, usage, err := askDescribeImageWithImage(ctx, image, isURL, isBlobURL, messages, prompt, language)
	if err != nil {
		return nil, describeImageAskOutput{}, err
	}

	return nil, describeImageAskOutput{
		Answer:    answer,
		Prompt:    prompt,
		Language:  language,
		ImageKind: kind,
		Model:     model,
		Usage:     usage,
	}, nil
}
