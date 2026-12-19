package mcpapi

import "github.com/modelcontextprotocol/go-sdk/mcp"

func init() {
	RegisterGenre("speechma", addSpeechmaTools)
}

func addSpeechmaTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "speechma_captcha",
		Description: "Get a SpeechMa captcha challenge: an image plus token, expiry, and session cookie as metadata text. Show the image, then pass the entered code with the token and cookie to speechma_tts. This tool only issues the challenge; it generates no speech.",
	}, speechmaCaptcha)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "speechma_tts",
		Description: "Verify a SpeechMa captcha code and generate speech audio (MP3) for text in a chosen voice. Returns the audio as an embedded audio content block. Use speechma_captcha first to get the token and cookie.",
	}, speechmaTTS)
}
