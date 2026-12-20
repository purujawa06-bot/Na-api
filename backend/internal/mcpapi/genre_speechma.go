package mcpapi

import "github.com/modelcontextprotocol/go-sdk/mcp"

func init() {
	RegisterGenre("speechma", addSpeechmaTools)
}

func addSpeechmaTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "speechma_captcha",
		Description: "Get a SpeechMa captcha challenge, store its image as self-hosted temp media, and return the public download URL plus token, expiry, and cookie. Show the image at download_url to the user, then pass the entered code with the token and cookie to speechma_tts. The file is temporary and auto-deleted after 10 minutes.",
	}, speechmaCaptcha)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "speechma_tts",
		Description: "Verify a SpeechMa captcha code and generate speech audio (MP3) for text in a chosen voice, stored as self-hosted temp media. Returns the public download URL as structured output. Use speechma_captcha first to get the token and cookie. The file is temporary and auto-deleted after 10 minutes.",
	}, speechmaTTS)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "speechma_voices",
		Description: "List voices from the SpeechMa catalogs (studio, hd, api, or all merged: 2,300+ voices), with optional language, gender, and search filters plus limit/offset paging. Use a returned id such as ai-id-id-documentary-m as the voice parameter of speechma_tts; dub voices are for dubbing only.",
	}, speechmaVoices)
}
